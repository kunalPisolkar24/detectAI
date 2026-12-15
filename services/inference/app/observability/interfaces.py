"""The app-facing seam: protocol only, no OTel imports.

The use case injects this, never the SDK: the domain must not know that
telemetry exists, and a boot without an endpoint must install nothing.
"""

from contextlib import AbstractContextManager
from typing import Protocol

from .inputs import AnnotateModelInput, RecordEngineDurationInput, TrackBatchInput


class Observability(Protocol):
    """Exception-safe context managers, not begin/end pairs: a raise still closes the bracket."""

    def annotate_model(self, annotate: AnnotateModelInput) -> None:
        """Fold the serving model onto the live span; the board facets on it."""
        ...

    def mark_failed(self, reason: str) -> None:
        """Mark the live span failed; the board's error share counts it."""
        ...

    def track_document(self) -> AbstractContextManager[None]:
        """Documents in flight, not successes."""
        ...

    def track_batch(self, track: TrackBatchInput) -> AbstractContextManager[None]:
        """One engine call: its width, and the chunks it holds."""
        ...

    def record_engine_duration(self, record: RecordEngineDurationInput) -> None:
        """The forward pass of one batch, for the per-model percentiles."""
        ...

    def shutdown(self) -> None: ...
