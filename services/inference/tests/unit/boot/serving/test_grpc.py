"""The server assembly: registrations, interceptor order, and the bind."""

from types import SimpleNamespace
from typing import Any, cast

import pytest
from grpc import aio

from app.boot.assembly.types import Runtime
from app.boot.serving import grpc as router
from app.config import Settings
from app.config.types import DeploymentEnvironment
from app.handlers.interceptors.auth import ApiKeyAuthInterceptor


class _FakeServer:
    def __init__(self, bound: int) -> None:
        self.bound = bound
        self.address = ""
        self.interceptors: list[Any] = []
        self.max_concurrent_rpcs = 0

    def add_insecure_port(self, address: str) -> int:
        self.address = address
        return self.bound


def _runtime(plane: DeploymentEnvironment, interceptor: Any = None) -> Runtime:
    settings = Settings.model_validate(
        {"api_key": "a" * 20, "max_inflight_requests": 4}
    )
    bundle = SimpleNamespace(
        settings=settings,
        plane=plane,
        analysis=object(),
        wiring=SimpleNamespace(observability=object(), server_interceptor=interceptor),
    )
    return cast(Runtime, cast(object, bundle))


def _spy(
    monkeypatch: pytest.MonkeyPatch, bound: int, calls: list[tuple[str, object]]
) -> _FakeServer:
    fake = _FakeServer(bound)

    def server(**kwargs: Any) -> _FakeServer:
        fake.interceptors = kwargs["interceptors"]
        fake.max_concurrent_rpcs = kwargs["maximum_concurrent_rpcs"]
        calls.append(("server", None))
        return fake

    def register(name: str):
        def record(*args: Any) -> None:
            calls.append((name, args[0]))

        return record

    monkeypatch.setattr(router.aio, "server", server)
    monkeypatch.setattr(
        router.health_pb2_grpc, "add_HealthServicer_to_server", register("health")
    )
    monkeypatch.setattr(
        router.pb_grpc, "add_InferenceServiceServicer_to_server", register("inference")
    )
    monkeypatch.setattr(
        router.reflection,
        "enable_server_reflection",
        lambda *a: calls.append(("reflection", a[0])),
    )
    return fake


def test_build_server_registers_the_contract_and_binds(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    calls: list[tuple[str, object]] = []
    fake = _spy(monkeypatch, 50051, calls)
    interceptor = cast(aio.ServerInterceptor, cast(object, object()))

    bundle = router.build_server(_runtime(DeploymentEnvironment.DEV, interceptor))

    assert bundle.server is fake
    assert bundle.health is calls[1][1]
    assert bundle.port == 50051
    assert fake.address == "[::]:50051"
    assert fake.max_concurrent_rpcs == 4
    assert fake.interceptors[0] is interceptor
    assert isinstance(fake.interceptors[1], ApiKeyAuthInterceptor)
    assert calls[2][1].__class__.__name__ == "InferenceServiceServicer"
    assert calls[3] == ("reflection", [router.SERVICE_NAME])


def test_reflection_stays_closed_outside_dev(monkeypatch: pytest.MonkeyPatch) -> None:
    calls: list[tuple[str, object]] = []
    _spy(monkeypatch, 50052, calls)

    router.build_server(_runtime(DeploymentEnvironment.PROD))

    assert [name for name, _ in calls] == ["server", "health", "inference"]


def test_a_port_that_cannot_bind_kills_the_boot(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    _spy(monkeypatch, 0, [])

    with pytest.raises(RuntimeError, match="failed to bind port 50051"):
        router.build_server(_runtime(DeploymentEnvironment.DEV))
