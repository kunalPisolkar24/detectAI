"""Grouped inputs for the analysis use case and the per-model runtime factory."""

from collections.abc import Mapping
from dataclasses import dataclass

from ..observability.interfaces import Observability
from .constants import ENGINE_POOL_WORKERS
from .engine.interfaces import Engine
from .preprocessing.service import DocumentPreprocessor
from .types import ModelRuntime


@dataclass(frozen=True, slots=True)
class AnalyzeDocumentInput:
    text: str
    model_id: str


@dataclass(frozen=True, slots=True)
class AnalysisDependencies:
    runtimes: Mapping[str, ModelRuntime]
    threshold: float
    observability: Observability


@dataclass(frozen=True, slots=True)
class BuildRuntimeInput:
    key: str
    preprocessor: DocumentPreprocessor
    engine: Engine
    batch_size: int
    max_inflight: int = ENGINE_POOL_WORKERS
    revision: str = ""
    providers: tuple[str, ...] = ()
