# Observability

Telemetry is a seam, not a requirement. With `OTEL_EXPORTER_OTLP_ENDPOINT` unset, boot wires `NullObservability` and creates zero SDK objects (OpenTelemetry = the traces/metrics/logs SDK). With an endpoint set, boot builds the full stack (traces, metrics, logs over OTLP/HTTP) or fails.

## How signals leave

```mermaid
graph LR
    START(["start: request or gauge"]) --> G{"endpoint set?"}
    G -->|"no"| NULL["NullObservability — no SDK objects"] --> END(["end: local logs only"])
    G -->|"yes"| TR["OTLP/HTTP: traces /v1/traces"]
    G -->|"yes"| ME["OTLP/HTTP: metrics /v1/metrics"]
    G -->|"yes"| LO["OTLP/HTTP: logs /v1/logs"]
    TR --> EP[("configured OTLP endpoint")]
    ME --> EP
    LO --> EP
    EP --> END(["end: exported"])
```

Exports are gzip-compressed and carry the New Relic license key in an `api-key` header (`app/observability/otel/otlp.py` shapes the paths and header for New Relic–style endpoints; the endpoint itself is configuration). Histogram metrics use DELTA temporality. Trace sampling follows `OTEL_TRACE_SAMPLE_RATIO`.

## What is recorded

Instrument names and attribute keys live in `app/observability/otel/constants.py` and are external contracts — dashboards query them by name. Do not rename casually.

Logs on stdout are JSON in both realizations (`app/observability/logger.py`, structlog over stdlib transport): `time`, `level`, `logger`, `msg`, plus `service`/`version`/`environment` once settings resolve, `trace_id`/`span_id` inside a span, and `stacktrace` on exceptions, gated by `LOG_LEVEL`. `app/main.py` configures at INFO with blank identity; assembly re-configures with the resolved level and identity. The wired `LogsAdapter` handler unwraps structlog records — event text is the OTLP body, remaining fields become attributes — while plain stdlib records (grpc, the hub client) pass through untouched to both sinks.

| Signal | Name | Shape |
| --- | --- | --- |
| Observable gauge | `inference_batch_size` | width of the last batch (not reset after) |
| Observable gauge | `inference_queue_depth` | documents admitted and in progress |
| Observable gauge | `inference_inflight_chunks` | chunks currently on the engine |
| Histogram | `inference_engine_duration_seconds` | one forward pass, attribute `model` |

Span attributes, set on the gRPC request span: `model.id`, `model.revision`, `inference.provider`. The gRPC instrumentation owns the span; the service only decorates it. Health and reflection traffic is filtered out (`PROBE_SERVICES`), so panels show inference calls only. Logs are JSON on stdout in both realizations; a wired boot adds the OTel handler on the root logger, which unwraps structlog records to body plus attributes.

Failed calls are marked explicitly on the live span. The gRPC instrumentation marks only some statuses as errors, so the handlers mark every contract code failed (`mark_failed`) — otherwise `INVALID_ARGUMENT` and `RESOURCE_EXHAUSTED` would reach the board as successes.

## One request, observed

```mermaid
sequenceDiagram
    autonumber
    participant C as client
    participant I as gRPC interceptor
    participant V as servicer / handlers
    participant A as DocumentAnalysis
    participant O as ObservabilityService

    C->>I: RPC (starts the request span)
    V->>A: analyze / stream
    A->>O: annotate_model(id, revision, provider)
    A->>O: track_document() — queue depth +1
    loop batches
        A->>O: track_batch(size) — batch and inflight gauges
        A->>O: record_engine_duration(model, seconds) (in finally)
    end
    alt call failed, shed, denied, or cancelled
        V->>O: mark_failed(status)
    end
    A-->>V: verdict or error
    V-->>C: verdict or status
    O->>O: queue/inflight gauges back down
```

`annotate_model` runs before the admission permit check, so a shed request is still attributed to the model that shed it.

## Shutdown

Teardown order (`app/boot/assembly/types.py`): close the model runtimes' pools first, log shutdown, then drain telemetry — spans, metrics, logs. Each adapter's drain is guarded and idempotent; a failed flush is logged, not fatal.

## Resource

One shared Resource per process: `service.name` and `service.version` from settings (version defaults to `dev` when unset), and both `deployment.environment` and `deployment.environment.name` carry the resolved plane (`dev` or `prod`).

## Next

- **[Configuration](../getting-started/configuration.md)** — the telemetry knobs.
- **[Design: observability](../../specification/observability.md)** — the inventory and export contract.
