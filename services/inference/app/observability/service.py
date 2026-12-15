"""The observability service itself: instruments, gauges, drain.

One class rather than a split telemetry layer: no caller wants the extra
hop, and the package is the only place that imports opentelemetry.
"""

import logging
import threading
from collections.abc import Iterator
from contextlib import contextmanager

import grpc
from opentelemetry import trace
from opentelemetry.exporter.otlp.proto.http import Compression
from opentelemetry.exporter.otlp.proto.http._log_exporter import OTLPLogExporter
from opentelemetry.exporter.otlp.proto.http.metric_exporter import OTLPMetricExporter
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.instrumentation.grpc import aio_server_interceptor, filters
from opentelemetry.metrics import Histogram as ApiHistogram
from opentelemetry.metrics import Meter, Observation
from opentelemetry.sdk.metrics import Histogram
from opentelemetry.sdk.metrics.export import AggregationTemporality
from opentelemetry.trace import Status, StatusCode

from .adapters import LogsAdapter, MetricsAdapter, TracesAdapter
from .constants import (
    ATTR_MODEL_ID,
    ATTR_MODEL_REVISION,
    ATTR_PROVIDER,
    INSTRUMENT_BATCH_SIZE,
    INSTRUMENT_ENGINE_DURATION,
    INSTRUMENT_INFLIGHT_CHUNKS,
    INSTRUMENT_QUEUE_DEPTH,
    PROBE_SERVICES,
)
from .inputs import (
    AnnotateModelInput,
    BuildObservabilityInput,
    ObservabilityDependencies,
    RecordEngineDurationInput,
    TrackBatchInput,
)
from .null import NullObservability
from .otlp import headers, logs_url, metrics_url, traces_url
from .resource import build_resource
from .types import ObservabilityWiring

logger = logging.getLogger(__name__)


def _is_inference_traffic(details: grpc.HandlerCallDetails) -> bool:
    """Keep the health check and the reflection schema out of the traffic panels."""
    probes = filters.any_of(*(filters.service_prefix(name) for name in PROBE_SERVICES))
    return not probes(details)


class _Gauge:
    """Lock-guarded: the use case runs on the event loop, but a thawed pool may share nothing."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._value = 0

    def add(self, delta: int) -> None:
        with self._lock:
            self._value += delta

    def set(self, value: int) -> None:
        with self._lock:
            self._value = value

    def value(self) -> int:
        with self._lock:
            return self._value


class ObservabilityService:
    """Instruments build from the adapters' own providers, never OTel globals."""

    def __init__(self, deps: ObservabilityDependencies) -> None:
        self._traces = deps.traces
        self._metrics = deps.metrics
        self._logs = deps.logs
        self._queue_depth = _Gauge()
        self._inflight_chunks = _Gauge()
        self._batch_size = _Gauge()
        meter: Meter = deps.metrics.meter()
        self._engine_duration: ApiHistogram = meter.create_histogram(
            INSTRUMENT_ENGINE_DURATION, unit="s"
        )
        meter.create_observable_gauge(
            INSTRUMENT_BATCH_SIZE, callbacks=[self._batch_size_value]
        )
        meter.create_observable_gauge(
            INSTRUMENT_QUEUE_DEPTH, callbacks=[self._queue_depth_value]
        )
        meter.create_observable_gauge(
            INSTRUMENT_INFLIGHT_CHUNKS, callbacks=[self._inflight_chunks_value]
        )

    def _batch_size_value(self, _options: object) -> Iterator[Observation]:
        yield Observation(self._batch_size.value())

    def _queue_depth_value(self, _options: object) -> Iterator[Observation]:
        yield Observation(self._queue_depth.value())

    def _inflight_chunks_value(self, _options: object) -> Iterator[Observation]:
        yield Observation(self._inflight_chunks.value())

    def annotate_model(self, annotate: AnnotateModelInput) -> None:
        """Fold the serving model onto the live span; the board facets on it.

        The current span is read from the ambient context, not from a tracer:
        the gRPC instrumentation owns the request span and this only decorates it.
        """
        span = trace.get_current_span()
        span.set_attribute(ATTR_MODEL_ID, annotate.model_id)
        span.set_attribute(ATTR_MODEL_REVISION, annotate.revision)
        span.set_attribute(ATTR_PROVIDER, annotate.provider)

    def mark_failed(self, reason: str) -> None:
        """Mark the live span failed.

        The gRPC instrumentation marks only a handful of statuses as failed, so
        the contract's own codes would reach the board as successes and the
        error share would miss them.
        """
        span = trace.get_current_span()
        span.set_status(Status(StatusCode.ERROR, description=reason))

    @contextmanager
    def track_document(self) -> Iterator[None]:
        """Gauge bracket only — no span; the gRPC instrumentation owns the request span."""
        self._queue_depth.add(1)
        try:
            yield
        finally:
            self._queue_depth.add(-1)

    @contextmanager
    def track_batch(self, track: TrackBatchInput) -> Iterator[None]:
        """The width of the batch, and the chunks it holds while the engine runs."""
        self._batch_size.set(track.size)
        self._inflight_chunks.add(track.size)
        try:
            yield
        finally:
            self._inflight_chunks.add(-track.size)

    def record_engine_duration(self, record: RecordEngineDurationInput) -> None:
        """The forward pass of one batch; the model attribute keeps the series unbroken
        across a revision bump."""
        self._engine_duration.record(record.seconds, {"model": record.model_id})

    def shutdown(self) -> None:
        """Spans -> metrics -> logs, per-adapter guarded and idempotent."""
        for adapter in (self._traces, self._metrics, self._logs):
            try:
                adapter.shutdown()
            except Exception:
                logger.warning(
                    "observability drain: %s flush failed",
                    type(adapter).__name__,
                    exc_info=True,
                )


def build_observability_service(build: BuildObservabilityInput) -> ObservabilityWiring:
    """Unset endpoint -> the null seam (zero SDK objects); otherwise build ready or fail the boot."""
    settings = build.settings
    endpoint = settings.otel_exporter_otlp_endpoint
    if endpoint is None:
        return ObservabilityWiring(
            observability=NullObservability(), server_interceptor=None
        )
    license_key = settings.new_relic_license_key
    # Catches a bypassed Settings gate with an immediate, named error.
    if license_key is None:
        raise RuntimeError("an OTLP endpoint demands its ingest license key")
    resource = build_resource(
        settings.otel_service_name,
        settings.otel_service_version or "dev",
        str(build.flick),
    )
    traces = TracesAdapter(
        OTLPSpanExporter(
            endpoint=traces_url(endpoint),
            headers=headers(license_key),
            compression=Compression.Gzip,
        ),
        sample_ratio=settings.otel_trace_sample_ratio,
    )
    metrics = MetricsAdapter(
        OTLPMetricExporter(
            endpoint=metrics_url(endpoint),
            headers=headers(license_key),
            compression=Compression.Gzip,
            preferred_temporality={
                Histogram: AggregationTemporality.DELTA,
            },
        ),
    )
    logs = LogsAdapter(
        OTLPLogExporter(
            endpoint=logs_url(endpoint),
            headers=headers(license_key),
            compression=Compression.Gzip,
        ),
    )
    traces.start(resource)
    metrics.start(resource)
    logs.start(resource)
    interceptor = aio_server_interceptor(
        tracer_provider=traces.provider(),
        filter_=_is_inference_traffic,
    )
    return ObservabilityWiring(
        observability=ObservabilityService(
            ObservabilityDependencies(traces=traces, metrics=metrics, logs=logs)
        ),
        server_interceptor=interceptor,
    )
