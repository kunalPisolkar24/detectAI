"""The analysis vocabulary: the streamed events and one model's runtime bundle."""

from concurrent.futures import Executor
from dataclasses import dataclass

from .engine.interfaces import Engine
from .postprocessing.types import DocumentVerdict
from .preprocessing.service import DocumentPreprocessor


@dataclass(frozen=True, slots=True)
class AnalysisStarted:
    """The document is admitted and windowed: its shape is known."""

    total_chars: int
    total_chunks: int


@dataclass(frozen=True, slots=True)
class AnalysisProgress:
    """The chunks scored so far."""

    processed_chunks: int
    total_chunks: int


@dataclass(frozen=True, slots=True)
class AnalysisFinished:
    """The document's verdict."""

    verdict: DocumentVerdict


AnalysisEvent = AnalysisStarted | AnalysisProgress | AnalysisFinished


@dataclass(frozen=True, slots=True)
class ModelRuntime:
    """One model's runtime: what a model_id resolves to."""

    key: str
    preprocessor: DocumentPreprocessor
    engine: Engine
    batch_size: int
    preparation_executor: Executor
    engine_executor: Executor
    max_inflight: int
    # The identity the serving slice reports: the pinned artifact revision and
    # the execution providers the session actually runs on.
    revision: str = ""
    providers: tuple[str, ...] = ()

    @property
    def provider(self) -> str:
        """The active execution provider: the first one the session runs on."""
        return self.providers[0] if self.providers else ""

    def close(self) -> None:
        """Close the pools the runtime opened."""
        self.preparation_executor.shutdown(wait=False)
        self.engine_executor.shutdown(wait=False)
