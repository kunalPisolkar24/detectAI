"""The serving lifecycle: signals, the health transition, and the graceful drain."""

import asyncio
import signal
from typing import Any, cast

import grpc_health.v1._async as health_aio
import pytest
from grpc import aio
from grpc_health.v1 import health_pb2

from app.boot.serving import lifecycle as serving
from app.boot.serving.constants import SERVICE_NAME
from app.boot.serving.inputs import ServeInput
from app.inference.interfaces import DocumentAnalyzer


class _Server:
    def __init__(self) -> None:
        self.started = False
        self.grace: float | None = None

    async def start(self) -> None:
        self.started = True

    async def stop(self, grace: float) -> None:
        self.grace = grace


class _Health:
    def __init__(self) -> None:
        self.calls: list[Any] = []

    async def set(self, name: str, status: int) -> None:
        self.calls.append((name, status))

    async def enter_graceful_shutdown(self) -> None:
        self.calls.append("graceful")


class _Analysis:
    def __init__(self) -> None:
        self.drained = False

    def begin_draining(self) -> None:
        self.drained = True


@pytest.mark.parametrize("grace,expected", [(None, 120), (7, 7)])
def test_serve_drains_in_order(grace: float | None, expected: float) -> None:
    server = _Server()
    health = _Health()
    analysis = _Analysis()
    stop = asyncio.Event()
    stop.set()

    aio_server = cast(aio.Server, cast(object, server))
    health_servicer = cast(health_aio.HealthServicer, cast(object, health))
    use_case = cast(DocumentAnalyzer, cast(object, analysis))
    serve_kwargs: dict[str, Any] = {}
    if grace is not None:
        serve_kwargs["grace"] = grace
    asyncio.run(
        serving.serve(
            ServeInput(
                server=aio_server,
                health_servicer=health_servicer,
                stop=stop,
                analysis=use_case,
                **serve_kwargs,
            )
        )
    )

    assert server.started is True
    assert server.grace == expected
    assert analysis.drained is True
    assert health.calls == [
        ("", health_pb2.HealthCheckResponse.SERVING),
        (SERVICE_NAME, health_pb2.HealthCheckResponse.SERVING),
        "graceful",
    ]


def test_both_termination_signals_set_the_stop_event(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    registered: dict[signal.Signals, Any] = {}

    class Loop:
        def add_signal_handler(self, sig: signal.Signals, handler: Any) -> None:
            registered[sig] = handler

    monkeypatch.setattr(serving.asyncio, "get_running_loop", lambda: Loop())

    async def scenario() -> asyncio.Event:
        return serving.wait_for_signal()

    stop = asyncio.run(scenario())

    assert set(registered) == {signal.SIGTERM, signal.SIGINT}
    registered[signal.SIGTERM]()
    assert stop.is_set()


def test_the_signal_fallback_works_on_loops_without_signal_support(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    registered: dict[signal.Signals, Any] = {}

    class Loop:
        def add_signal_handler(self, sig: signal.Signals, handler: Any) -> None:
            raise NotImplementedError

    monkeypatch.setattr(serving.asyncio, "get_running_loop", lambda: Loop())
    monkeypatch.setattr(
        serving.signal,
        "signal",
        lambda sig, handler: registered.__setitem__(sig, handler),
    )

    async def scenario() -> asyncio.Event:
        return serving.wait_for_signal()

    stop = asyncio.run(scenario())

    assert set(registered) == {signal.SIGTERM, signal.SIGINT}
    registered[signal.SIGINT]()
    assert stop.is_set()
