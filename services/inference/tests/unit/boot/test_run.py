"""The boot sequence: stages in order, reflection by plane, and teardown on
every exit path.
"""

import asyncio
import importlib
from types import SimpleNamespace
from typing import Any

import pytest

from app.config import Settings
from app.inference.analysis import DocumentAnalysis

boot = importlib.import_module("app.boot.run")


class _Boom(RuntimeError):
    pass


def _settings() -> Settings:
    return Settings.model_validate({"api_key": "a" * 20})


@pytest.fixture
def calls(monkeypatch: pytest.MonkeyPatch) -> dict[str, list[Any]]:
    """Replace every boot stage with a recorder; return the shared call log."""
    log: dict[str, list[Any]] = {"calls": [], "serve": [], "build_server": []}
    settings = _settings()
    observability = SimpleNamespace(shutdown=lambda: log["calls"].append("shutdown"))
    interceptor = object()
    wiring = SimpleNamespace(observability=observability, server_interceptor=interceptor)
    runtime = SimpleNamespace(key="spark", max_inflight=2)
    bundle = SimpleNamespace(server=object(), health=object(), port=50051)

    def record(name: str, result: Any):
        def stage(*args: Any, **kwargs: Any) -> Any:
            log["calls"].append(name)
            return result

        return stage

    def build(**kwargs: Any) -> Any:
        log["calls"].append("build_server")
        log["build_server"].append(kwargs)
        return bundle

    async def serve(*args: Any, **kwargs: Any) -> None:
        log["calls"].append("serve")
        log["serve"].append((args, kwargs))

    def info(message: str, *args: object) -> None:
        if message == "inference shutdown complete":
            log["calls"].append("shutdown log")

    monkeypatch.setattr(boot, "resolve_plane", record("plane", "dev"))
    monkeypatch.setattr(boot, "resolve_settings", record("settings", settings))
    monkeypatch.setattr(boot, "build_observability_service", record("observability", wiring))
    monkeypatch.setattr(boot, "ensure_model_artifacts", record("artifacts", {"spark": object()}))
    monkeypatch.setattr(boot, "load_models", record("load", {"spark": object()}))
    monkeypatch.setattr(boot, "build_runtimes", record("runtimes", {"spark": runtime}))
    monkeypatch.setattr(boot, "warm_runtimes", record("warm", None))
    monkeypatch.setattr(boot, "close_runtimes", record("close", None))
    monkeypatch.setattr(boot, "build_server", build)
    monkeypatch.setattr(boot, "wait_for_signal", lambda: object())
    monkeypatch.setattr(boot, "serve", serve)
    monkeypatch.setattr(boot, "logger", SimpleNamespace(info=info))
    return log


def test_the_boot_stages_run_in_order(calls: dict[str, list[Any]]) -> None:
    asyncio.run(boot.run())

    assert calls["calls"] == [
        "plane",
        "settings",
        "observability",
        "artifacts",
        "load",
        "runtimes",
        "warm",
        "build_server",
        "serve",
        "close",
        "shutdown log",
        "shutdown",
    ]


def test_the_server_gets_the_boot_outputs(calls: dict[str, list[Any]]) -> None:
    asyncio.run(boot.run())

    kwargs = calls["build_server"][0]
    settings = _settings()
    assert kwargs["port"] == settings.grpc_port
    assert kwargs["api_key"] == settings.api_key
    assert kwargs["max_inflight_requests"] == settings.max_inflight_requests
    assert kwargs["enable_reflection"] is True
    assert isinstance(kwargs["analysis"], DocumentAnalysis)
    assert kwargs["observability"] is not None
    assert kwargs["server_interceptor"] is not None


@pytest.mark.parametrize("plane,reflection", [("dev", True), ("prod", False)])
def test_reflection_follows_the_plane(
    calls: dict[str, list[Any]],
    monkeypatch: pytest.MonkeyPatch,
    plane: str,
    reflection: bool,
) -> None:
    monkeypatch.setattr(boot, "resolve_plane", lambda: plane)

    asyncio.run(boot.run())

    assert calls["build_server"][0]["enable_reflection"] is reflection


def test_the_runtimes_and_observability_close_when_serving_fails(
    calls: dict[str, list[Any]], monkeypatch: pytest.MonkeyPatch
) -> None:
    async def failing_serve(*args: Any, **kwargs: Any) -> None:
        calls["calls"].append("serve")
        raise _Boom("the server died")

    monkeypatch.setattr(boot, "serve", failing_serve)

    with pytest.raises(_Boom, match="the server died"):
        asyncio.run(boot.run())

    assert calls["calls"][-3:] == ["close", "shutdown log", "shutdown"]


def test_a_model_that_cannot_warm_still_closes_the_runtimes(
    calls: dict[str, list[Any]], monkeypatch: pytest.MonkeyPatch
) -> None:
    def failing_warm(runtimes: Any) -> None:
        calls["calls"].append("warm")
        raise _Boom("the model cannot score")

    monkeypatch.setattr(boot, "warm_runtimes", failing_warm)

    with pytest.raises(_Boom, match="the model cannot score"):
        asyncio.run(boot.run())

    assert calls["calls"][-3:] == ["close", "shutdown log", "shutdown"]
    assert calls["serve"] == []
