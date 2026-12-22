"""The observability seam and its factory."""

from .inputs import (
    AnnotateModelInput,
    BuildObservabilityInput,
    ObservabilityDependencies,
    RecordEngineDurationInput,
    TrackBatchInput,
)
from .interfaces import Observability
from .null import NullObservability
from .otel.boot import build_observability_service
from .otel.service import ObservabilityService
from .types import ObservabilityWiring

__all__ = [
    "AnnotateModelInput",
    "BuildObservabilityInput",
    "NullObservability",
    "Observability",
    "ObservabilityDependencies",
    "ObservabilityService",
    "ObservabilityWiring",
    "RecordEngineDurationInput",
    "TrackBatchInput",
    "build_observability_service",
]
