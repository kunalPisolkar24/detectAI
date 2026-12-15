"""The boot entry point: build, serve, and close on every exit path."""

import asyncio
import importlib
from types import SimpleNamespace
from typing import Any

import pytest

boot = importlib.import_module("app.boot.run")


class _Boom(RuntimeError):
    pass


@pytest.fixture
def calls(monkeypatch: pytest.MonkeyPatch) -> dict[str, Any]:
    log: dict[str, Any] = {"order": [], "serve": []}
    runtime = SimpleNamespace(
        analysis=object(), close=lambda: log["order"].append("close")
    )
    bundle = SimpleNamespace(server=object(), health=object())
    log["runtime"] = runtime
    log["bundle"] = bundle

    def build() -> Any:
        log["order"].append("build")
        return runtime

    def build_server(received: Any) -> Any:
        log["order"].append("build_server")
        log["serve"].append(received)
        return bundle

    async def serve(*args: Any) -> None:
        log["order"].append("serve")
        log["serve"].append(args)

    monkeypatch.setattr(boot, "build", build)
    monkeypatch.setattr(boot, "build_server", build_server)
    monkeypatch.setattr(boot, "wait_for_signal", lambda: "stop")
    monkeypatch.setattr(boot, "serve", serve)
    return log


def test_the_boot_stages_run_in_order(calls: dict[str, Any]) -> None:
    asyncio.run(boot.run())

    assert calls["order"] == ["build", "build_server", "serve", "close"]


def test_the_server_gets_the_built_runtime(calls: dict[str, Any]) -> None:
    asyncio.run(boot.run())

    assert calls["serve"][0] is calls["runtime"]
    serve_input = calls["serve"][1][0]
    assert serve_input.server is calls["bundle"].server
    assert serve_input.health_servicer is calls["bundle"].health
    assert serve_input.stop == "stop"
    assert serve_input.analysis is calls["runtime"].analysis


def test_the_runtime_closes_when_serving_fails(
    calls: dict[str, Any], monkeypatch: pytest.MonkeyPatch
) -> None:
    async def failing_serve(*args: Any) -> None:
        raise _Boom("the server died")

    monkeypatch.setattr(boot, "serve", failing_serve)

    with pytest.raises(_Boom, match="the server died"):
        asyncio.run(boot.run())

    assert calls["order"][-1] == "close"
