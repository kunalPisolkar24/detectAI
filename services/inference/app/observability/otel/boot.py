"""The wired boot: one shared Resource, three injected exporters, gRPC instrumentation.

Unset endpoint -> NullObservability (zero SDK objects); otherwise the build
either returns ready or fails the boot — there is no degraded middle state.
"""

import grpc
from opentelemetry.exporter.otlp.proto.http import Compression
from opentelemetry.exporter.otlp.proto.http._log_exporter import OTLPLogExporter
from opentelemetry.exporter.otlp.proto.http.metric_exporter import OTLPMetricExporter
from opentelemetry.exporter.otlp.proto.http.trace_exporter import OTLPSpanExporter
from opentelemetry.instrumentation.grpc import aio_server_interceptor, filters
from opentelemetry.sdk.metrics import Histogram
from opentelemetry.sdk.metrics.export import AggregationTemporality

from ..adapters import LogsAdapter, MetricsAdapter, TracesAdapter
from ..inputs import BuildObservabilityInput, ObservabilityDependencies
from ..null import NullObservability
from ..types import ObservabilityWiring
from .constants import PROBE_SERVICES
from .otlp import headers, logs_url, metrics_url, traces_url
from .resource import build_resource
from .service import ObservabilityService


def _is_inference_traffic(details: grpc.HandlerCallDetails) -> bool:
    """Keep the health check and the reflection schema out of the traffic panels."""
    probes = filters.any_of(*(filters.service_prefix(name) for name in PROBE_SERVICES))
    return not probes(details)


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
