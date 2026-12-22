"""The load port: the loading slice's entire view of the pulled artifacts."""

from collections.abc import Mapping
from pathlib import Path
from typing import Protocol

from .types import LoadedModel


class ModelLoader(Protocol):
    def load_all(self, artifacts: Mapping[str, Path]) -> Mapping[str, LoadedModel]:
        """Build every pulled model; the first failure aborts with ModelLoadError."""
        ...
