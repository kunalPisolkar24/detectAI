"""The disabled realization: zero SDK objects, one code path at the call sites."""

from collections.abc import Iterator
from contextlib import contextmanager

from .inputs import AnnotateModelInput, RecordEngineDurationInput, TrackBatchInput


class NullObservability:
    """Zero SDK objects: the use case keeps one code path with no endpoint branches."""

    def annotate_model(self, annotate: AnnotateModelInput) -> None:
        pass

    def mark_failed(self, reason: str) -> None:
        pass

    @contextmanager
    def track_document(self) -> Iterator[None]:
        yield

    @contextmanager
    def track_batch(self, track: TrackBatchInput) -> Iterator[None]:
        yield  # no gauge exists to open when nothing is installed

    def record_engine_duration(self, record: RecordEngineDurationInput) -> None:
        pass

    def shutdown(self) -> None:
        pass
