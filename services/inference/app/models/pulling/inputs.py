"""Grouped construction inputs for the pull orchestrator."""

from collections.abc import Sequence
from dataclasses import dataclass

from .interfaces import ArtifactStore
from .types import ModelSpec


@dataclass(frozen=True, slots=True)
class ModelArtifactManagerDependencies:
    specs: Sequence[ModelSpec]
    store: ArtifactStore
