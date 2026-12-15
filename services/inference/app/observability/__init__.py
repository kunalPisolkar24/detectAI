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
from .service import ObservabilityService, build_observability_service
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
