"""The observability service itself: instruments, in-flight gauge, drain.

One class rather than a split telemetry layer: no caller wants the extra
hop, and the package is the only place that imports opentelemetry.
"""

import logging
import threading
from collections.abc import Iterator
from contextlib import contextmanager

from opentelemetry.exporter.otlp.proto.http import Compression
from opentelemetry.exporter.otlp.proto.http._log_exporter import OTLPLogExporter
from opentelemetry.exporter.otlp.proto.http.metric_exporter import OTLPMetricExporter
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.instrumentation.fastapi import FastAPIInstrumentor
from opentelemetry.metrics import Counter as ApiCounter
from opentelemetry.metrics import Histogram as ApiHistogram
from opentelemetry.metrics import Meter, Observation
from opentelemetry.sdk.metrics import Counter, Histogram
from opentelemetry.sdk.metrics.export import AggregationTemporality
from opentelemetry.trace import Tracer

from .adapters import LogsAdapter, MetricsAdapter, TracesAdapter
from .constants import (
    ATTR_DOCUMENT_SIZE_BYTES,
    ATTR_ERROR_TYPE,
    ATTR_MIME_TYPE,
    ATTR_REASON,
    ATTR_STATUS,
    EXTRACTION_SPAN_NAME,
    INSTRUMENT_DURATION,
    INSTRUMENT_FAILURES,
    INSTRUMENT_IN_FLIGHT,
    INSTRUMENT_PARSED,
    INSTRUMENT_REJECTIONS,
    INSTRUMENT_TIMEOUTS,
    UNREADABLE_ERROR_TYPE,
)
from .inputs import (
    BuildObservabilityInput,
    ObservabilityDependencies,
    RecordExtractionInput,
    TrackExtractionInput,
)
from .interfaces import Observability
from .null import NullObservability
from .otlp import headers, logs_url, metrics_url, traces_url
from .resource import build_resource
from .types import ExtractionOutcome, RejectionReason

logger = logging.getLogger(__name__)


class _InFlight:
    """Lock-guarded: not an event-loop race, but a thawed Lambda may share nothing."""

    def __init__(self) -> None:
        self._lock = threading.Lock()
        self._count = 0

    def begin(self) -> None:
        with self._lock:
            self._count += 1

    def end(self) -> None:
        with self._lock:
            self._count -= 1

    def value(self) -> int:
        with self._lock:
            return self._count


class ObservabilityService:
    """Instruments build from the adapters' own providers, never OTel globals."""

    def __init__(self, deps: ObservabilityDependencies) -> None:
        self._traces = deps.traces
        self._metrics = deps.metrics
        self._logs = deps.logs
        self._in_flight = _InFlight()
        self._tracer: Tracer = deps.traces.provider().get_tracer(__name__)
        meter: Meter = deps.metrics.meter()
        self._rejections: ApiCounter = meter.create_counter(INSTRUMENT_REJECTIONS)
        self._parsed: ApiCounter = meter.create_counter(INSTRUMENT_PARSED)
        self._failures: ApiCounter = meter.create_counter(INSTRUMENT_FAILURES)
        self._timeouts: ApiCounter = meter.create_counter(INSTRUMENT_TIMEOUTS)
        self._duration: ApiHistogram = meter.create_histogram(INSTRUMENT_DURATION, unit="s")
        meter.create_observable_gauge(INSTRUMENT_IN_FLIGHT, callbacks=[self._in_flight_value])

    def _in_flight_value(self, _options: object) -> Iterator[Observation]:
        yield Observation(self._in_flight.value())

    @contextmanager
    def track_request(self) -> Iterator[None]:
        """Gauge bracket only — no span; FastAPI instrumentation owns the request span."""
        self._in_flight.begin()
        try:
            yield
        finally:
            self._in_flight.end()

    @contextmanager
    def track_extraction(self, track: TrackExtractionInput) -> Iterator[None]:
        with self._tracer.start_as_current_span(
            EXTRACTION_SPAN_NAME,
            attributes={
                ATTR_MIME_TYPE: track.mime_type,
                ATTR_DOCUMENT_SIZE_BYTES: track.document_size_bytes,
            },
        ):
            yield

    def record_rejection(self, reason: RejectionReason) -> None:
        self._rejections.add(1, {ATTR_REASON: str(reason)})

    def record_extraction(self, record: RecordExtractionInput) -> None:
        """Timeout is not also a failure, so sums of the counters never double count."""
        verdict = {ATTR_MIME_TYPE: record.mime_type, ATTR_STATUS: str(record.outcome)}
        if record.outcome in (ExtractionOutcome.OK, ExtractionOutcome.TRUNCATED):
            self._parsed.add(1, verdict)
        elif record.outcome == ExtractionOutcome.TIMEOUT:
            self._timeouts.add(1, {ATTR_MIME_TYPE: record.mime_type})
        elif record.outcome == ExtractionOutcome.UNREADABLE:
            self._failures.add(
                1, {ATTR_MIME_TYPE: record.mime_type, ATTR_ERROR_TYPE: UNREADABLE_ERROR_TYPE}
            )
        self._duration.record(record.duration_seconds, verdict)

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


def build_observability_service(build: BuildObservabilityInput) -> Observability:
    """Unset endpoint -> NullObservability (zero SDK objects); otherwise build ready or fail the boot."""
    settings = build.settings
    app = build.app
    # app is only consumed by the wired build; the disabled path installs nothing.
    endpoint = settings.otel_exporter_otlp_endpoint
    if endpoint is None:
        return NullObservability()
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
                Counter: AggregationTemporality.DELTA,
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
    FastAPIInstrumentor.instrument_app(app, tracer_provider=traces.provider())
    # Starlette builds the middleware stack lazily inside the lifespan probe,
    # so rebuilding once here puts the ASGI spans on the serving path.
    app.middleware_stack = app.build_middleware_stack()
    return ObservabilityService(
        ObservabilityDependencies(traces=traces, metrics=metrics, logs=logs)
    )
