"""The production gRPC boot on an ephemeral port: the health servicer answers
SERVING through a real channel, the stop event drains gracefully, the
x-api-key gate rejects unkeyed calls before dispatch, and the dev plane's
reflection answers the schema without a key.
"""

import asyncio
from collections.abc import AsyncIterator
from types import SimpleNamespace
from typing import Any, cast

import grpc
import grpc_health.v1._async as health_aio
import pytest
from grpc import aio
from grpc_health.v1 import health_pb2, health_pb2_grpc
from grpc_reflection.v1alpha import reflection, reflection_pb2

from app.boot.assembly.types import Runtime
from app.boot.serving.grpc import build_server
from app.boot.serving.inputs import ServeInput
from app.boot.serving.lifecycle import serve
from app.config import Settings
from app.config.types import DeploymentEnvironment
from app.inference.service import DocumentAnalysis
from app.observability import NullObservability
from proto.inference import inference_service_pb2 as pb
from proto.inference import inference_service_pb2_grpc

from .conftest import BlockingEngine, StubEngine, build_analysis

_BOOT_KEY = "boot-integration-key"
_MAX_INFLIGHT_REQUESTS = 8
_REFLECTION_METHOD = f"/{reflection.SERVICE_NAME}/ServerReflectionInfo"


def _runtime(
    analysis: DocumentAnalysis,
    max_inflight_requests: int,
    enable_reflection: bool,
) -> Runtime:
    settings = Settings.model_validate(
        {"api_key": _BOOT_KEY, "max_inflight_requests": max_inflight_requests}
    )
    wiring = SimpleNamespace(observability=NullObservability(), server_interceptor=None)
    bundle = SimpleNamespace(
        settings=settings,
        plane=DeploymentEnvironment.DEV
        if enable_reflection
        else DeploymentEnvironment.PROD,
        analysis=analysis,
        wiring=wiring,
    )
    return cast(Runtime, cast(object, bundle))


async def _booted(
    analysis: DocumentAnalysis,
    max_inflight_requests: int = _MAX_INFLIGHT_REQUESTS,
    enable_reflection: bool = False,
) -> AsyncIterator[tuple[int, asyncio.Task[None], health_aio.HealthServicer]]:
    """The server on an ephemeral port, stopped whatever the probe does."""
    stop = asyncio.Event()
    bundle = build_server(_runtime(analysis, max_inflight_requests, enable_reflection))
    serving = asyncio.create_task(
        serve(
            ServeInput(
                server=bundle.server,
                health_servicer=bundle.health,
                stop=stop,
                analysis=analysis,
            )
        )
    )
    try:
        yield bundle.port, serving, bundle.health
    finally:
        stop.set()
        await serving


def test_the_production_boot_serves_health_on_an_ephemeral_port(
    analysis: DocumentAnalysis,
) -> None:
    asyncio.run(_serve_and_probe(analysis))


async def _serve_and_probe(analysis: DocumentAnalysis) -> None:
    async for port, _serve, _health in _booted(analysis):
        async with aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            await asyncio.wait_for(channel.channel_ready(), timeout=5.0)
            stub = cast(Any, health_pb2_grpc.HealthStub(channel))
            response = await stub.Check(health_pb2.HealthCheckRequest(service=""))
            assert response.status == health_pb2.HealthCheckResponse.SERVING
            named = await stub.Check(
                health_pb2.HealthCheckRequest(service="inference.v1.InferenceService")
            )
            assert named.status == health_pb2.HealthCheckResponse.SERVING


def test_an_unknown_health_service_is_not_found(analysis: DocumentAnalysis) -> None:
    asyncio.run(_probe_unknown_service(analysis))


async def _probe_unknown_service(analysis: DocumentAnalysis) -> None:
    async for port, _serve, _health in _booted(analysis):
        async with aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            stub = cast(Any, health_pb2_grpc.HealthStub(channel))
            with pytest.raises(aio.AioRpcError) as failure:
                await stub.Check(health_pb2.HealthCheckRequest(service="not.a.service"))

            assert failure.value.code() == grpc.StatusCode.NOT_FOUND


def test_an_overlong_submission_is_refused_at_the_rpc() -> None:
    asyncio.run(_probe_the_text_limit())


async def _probe_the_text_limit() -> None:
    analysis = build_analysis(StubEngine(), max_text_chars=8)
    async for port, _serve, _health in _booted(analysis):
        async with aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            detect = cast(
                Any, inference_service_pb2_grpc.InferenceServiceStub(channel).Detect
            )
            overlong = await _detect_code(
                detect,
                pb.DetectRequest(text="more than eight characters"),
                api_key=_BOOT_KEY,
            )

            assert overlong == grpc.StatusCode.INVALID_ARGUMENT


def test_the_gate_rejects_unkeyed_calls_and_admits_keyed_ones(
    analysis: DocumentAnalysis,
) -> None:
    asyncio.run(_probe_the_gate(analysis))


async def _probe_the_gate(analysis: DocumentAnalysis) -> None:
    async for port, _serve, _health in _booted(analysis):
        async with aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            detect = cast(
                Any, inference_service_pb2_grpc.InferenceServiceStub(channel).Detect
            )

            unkeyed = await _detect_code(detect, pb.DetectRequest(text="x"))
            assert unkeyed == grpc.StatusCode.UNAUTHENTICATED

            wrong = await _detect_code(
                detect, pb.DetectRequest(text="x"), api_key="wrong-key-at-least-16"
            )
            assert wrong == grpc.StatusCode.UNAUTHENTICATED

            keyed = await _detect_code(
                detect, pb.DetectRequest(text="x"), api_key=_BOOT_KEY
            )
            assert keyed is None


async def _detect_code(
    detect, request, api_key: str | None = None
) -> grpc.StatusCode | None:
    """One Detect call; the real channel surfaces the outcome through AioRpcError."""
    metadata = () if api_key is None else (("x-api-key", api_key),)
    try:
        await detect(request, metadata=metadata)
    except aio.AioRpcError as error:
        return error.code()
    return None


def test_the_streaming_rpc_answers_started_progress_and_the_result(
    analysis: DocumentAnalysis,
) -> None:
    asyncio.run(_stream_a_document(analysis))


async def _stream_a_document(analysis: DocumentAnalysis) -> None:
    async for port, _serve, _health in _booted(analysis):
        async with aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            analyze = inference_service_pb2_grpc.InferenceServiceStub(
                channel
            ).AnalyzeDocument
            request = pb.AnalyzeDocumentRequest(text="a handful of words to analyse")
            events = [
                event
                async for event in analyze(
                    request, metadata=(("x-api-key", _BOOT_KEY),)
                )
            ]

            assert [event.WhichOneof("event") for event in events] == [
                "started",
                "progress",
                "result",
            ]
            assert events[0].started.total_chars == len(request.text)
            assert events[0].started.total_chunks == 1
            assert events[-1].result.model_id == "spark"


def test_a_client_disconnect_mid_stream_leaves_the_server_serving() -> None:
    asyncio.run(_probe_the_disconnect())


async def _probe_the_disconnect() -> None:
    engine = BlockingEngine()
    analysis = build_analysis(engine)
    async for port, _serve, _health in _booted(analysis):
        async with aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            analyze = inference_service_pb2_grpc.InferenceServiceStub(
                channel
            ).AnalyzeDocument
            request = pb.AnalyzeDocumentRequest(text="a handful of words to analyse")
            call = analyze(request, metadata=(("x-api-key", _BOOT_KEY),))
            try:
                first = await call.read()
                assert first.WhichOneof("event") == "started"
                assert await asyncio.to_thread(engine.entered.wait, 5.0)
                call.cancel()
            finally:
                engine.release.set()

            # The client observes its own cancellation; the server-side code
            # is asserted from the span in the observability boot test.
            with pytest.raises(asyncio.CancelledError):
                await call.read()

            keyed = await _detect_code(
                inference_service_pb2_grpc.InferenceServiceStub(channel).Detect,
                pb.DetectRequest(text="x"),
                api_key=_BOOT_KEY,
            )
            assert keyed is None


def test_the_server_sheds_the_request_past_its_concurrency_limit() -> None:
    asyncio.run(_probe_the_limit())


def test_the_dev_plane_answers_reflection_without_a_key(
    analysis: DocumentAnalysis,
) -> None:
    asyncio.run(_probe_reflection(analysis))


async def _probe_reflection(analysis: DocumentAnalysis) -> None:
    async for port, _serve, _health in _booted(analysis, enable_reflection=True):
        async with aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            responses = await _reflection_responses(channel)

            services = responses[0].list_services_response.service
            assert [service.name for service in services] == [
                "inference.v1.InferenceService"
            ]


def test_a_plane_without_reflection_keeps_the_schema_closed(
    analysis: DocumentAnalysis,
) -> None:
    asyncio.run(_probe_the_closed_schema(analysis))


async def _probe_the_closed_schema(analysis: DocumentAnalysis) -> None:
    async for port, _serve, _health in _booted(analysis):
        async with aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            call = channel.stream_stream(
                _REFLECTION_METHOD,
                request_serializer=reflection_pb2.ServerReflectionRequest.SerializeToString,
                response_deserializer=reflection_pb2.ServerReflectionResponse.FromString,
            )
            request = reflection_pb2.ServerReflectionRequest(list_services="")

            with pytest.raises(aio.AioRpcError) as failure:
                async for _ in call(
                    iter([request]), metadata=(("x-api-key", _BOOT_KEY),)
                ):
                    pass

            assert failure.value.code() == grpc.StatusCode.UNIMPLEMENTED


async def _reflection_responses(
    channel: aio.Channel,
) -> list[reflection_pb2.ServerReflectionResponse]:
    call = channel.stream_stream(
        _REFLECTION_METHOD,
        request_serializer=reflection_pb2.ServerReflectionRequest.SerializeToString,
        response_deserializer=reflection_pb2.ServerReflectionResponse.FromString,
    )
    request = reflection_pb2.ServerReflectionRequest(list_services="")
    return [response async for response in call(iter([request]))]


async def _probe_the_limit() -> None:
    engine = BlockingEngine()
    analysis = build_analysis(engine)
    async for port, _serve, _health in _booted(analysis, max_inflight_requests=1):
        async with aio.insecure_channel(f"127.0.0.1:{port}") as channel:
            detect = cast(
                Any, inference_service_pb2_grpc.InferenceServiceStub(channel).Detect
            )
            metadata = (("x-api-key", _BOOT_KEY),)

            async def first_call(
                stub: Any = detect,
                meta: tuple[tuple[str, str], ...] = metadata,
            ) -> None:
                await stub(pb.DetectRequest(text="x"), metadata=meta)

            first = asyncio.create_task(first_call())
            try:
                assert await asyncio.to_thread(engine.entered.wait, 5.0)

                second = await _detect_code(
                    detect, pb.DetectRequest(text="x"), api_key=_BOOT_KEY
                )

                assert second == grpc.StatusCode.RESOURCE_EXHAUSTED
            finally:
                engine.release.set()
                await first

            # A shed request must not flip readiness, even while the server's
            # RPC cap is busy: the health status stays SERVING.
            assert _health._server_status[""] == health_pb2.HealthCheckResponse.SERVING
