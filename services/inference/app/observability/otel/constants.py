"""Frozen instrument names and attribute keys; dashboards query them by name."""

INSTRUMENT_BATCH_SIZE = "inference_batch_size"  # ObservableGauge — no attributes
INSTRUMENT_QUEUE_DEPTH = "inference_queue_depth"  # ObservableGauge — no attributes
INSTRUMENT_INFLIGHT_CHUNKS = (
    "inference_inflight_chunks"  # ObservableGauge — no attributes
)
INSTRUMENT_ENGINE_DURATION = "inference_engine_duration_seconds"  # Histogram — model

# The span attributes the board's per-model panel facets on.
ATTR_MODEL_ID = "model.id"
ATTR_MODEL_REVISION = "model.revision"
ATTR_PROVIDER = "inference.provider"

# The services that answer probes and the schema, never inference traffic.
PROBE_SERVICES = ("grpc.health.v1.Health", "grpc.reflection.v1alpha.ServerReflection")

TRACES_PATH = "/v1/traces"
METRICS_PATH = "/v1/metrics"
LOGS_PATH = "/v1/logs"
