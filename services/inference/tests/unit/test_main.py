"""The process entry point delegates the whole boot to boot.run."""

import pytest

from app import main as entry


def test_main_runs_the_boot(monkeypatch: pytest.MonkeyPatch) -> None:
    calls: list[str] = []

    async def run() -> None:
        calls.append("run")

    monkeypatch.setattr(entry, "run", run)

    entry.main()

    assert calls == ["run"]
