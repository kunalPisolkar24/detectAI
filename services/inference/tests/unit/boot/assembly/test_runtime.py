"""Process runtime teardown: pools close before telemetry drains."""

import io
import logging
from types import SimpleNamespace
from typing import Any, cast

import pytest

from app.boot.assembly import types as module
from app.observability.logger import configure_logging


def test_close_walks_runtimes_then_drains(caplog: pytest.LogCaptureFixture) -> None:
    calls: list[str] = []
    runtimes = {
        key: SimpleNamespace(close=lambda key=key: calls.append(key))
        for key in ("spark", "flare")
    }
    wiring = SimpleNamespace(
        observability=SimpleNamespace(shutdown=lambda: calls.append("shutdown"))
    )

    configure_logging(stream=io.StringIO())
    with caplog.at_level(logging.INFO):
        module.close(cast(Any, runtimes), cast(Any, wiring))

    assert calls == ["flare", "spark", "shutdown"]
    assert any(
        isinstance(record.msg, dict)
        and record.msg.get("event") == "inference shutdown complete"
        for record in caplog.records
    )


def test_the_bundle_delegates_its_close(monkeypatch: Any) -> None:
    calls: list[str] = []
    monkeypatch.setattr(module, "close", lambda runtimes, wiring: calls.append("close"))
    bundle = module.Runtime(
        settings=cast(Any, object()),
        plane=module.DeploymentEnvironment.DEV,
        analysis=cast(Any, object()),
        wiring=cast(Any, object()),
        runtimes=cast(Any, {}),
    )

    bundle.close()

    assert calls == ["close"]
