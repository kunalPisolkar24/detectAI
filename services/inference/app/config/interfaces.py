"""The config plane contract: one interface, two planes, read once each at construction."""

from typing import Protocol


class ConfigProvider(Protocol):
    def get(self, key: str, default: str | None = None) -> str | None:
        """Absence is a normal answer (None), never an error."""
        ...


class AwsPlane(Protocol):
    """Fetch happens once, at the adapter's own construction; satisfied structurally."""

    def fetch(self) -> dict[str, str]: ...
