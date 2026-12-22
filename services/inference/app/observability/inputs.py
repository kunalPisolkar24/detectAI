"""Grouped inputs for the observability seam, its service, and its factory."""

from __future__ import annotations

from dataclasses import dataclass
from typing import TYPE_CHECKING

from ..config.types import DeploymentEnvironment

if TYPE_CHECKING:
    from ..config.settings import Settings
    from .adapters import LogsAdapter, MetricsAdapter, TracesAdapter


@dataclass(frozen=True, slots=True)
class AnnotateModelInput:
    model_id: str
    revision: str
    provider: str


@dataclass(frozen=True, slots=True)
class TrackBatchInput:
    size: int


@dataclass(frozen=True, slots=True)
class RecordEngineDurationInput:
    model_id: str
    seconds: float


@dataclass(frozen=True, slots=True)
class ObservabilityDependencies:
    traces: TracesAdapter
    metrics: MetricsAdapter
    logs: LogsAdapter


@dataclass(frozen=True, slots=True)
class BuildObservabilityInput:
    settings: Settings
    flick: DeploymentEnvironment
