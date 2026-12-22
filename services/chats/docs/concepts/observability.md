# Observability

Logs, traces, and metrics — or nothing. One env var switches the whole build: `OTEL_EXPORTER_OTLP_ENDPOINT`. No metrics endpoint, no partial state.

## The gate

| Endpoint setting | What boots |
|------------------|------------|
| unset/blank | `NullTelemetry` — no SDK objects, every call a no-op |
| set | full OTel pipeline; requires `NEW_RELIC_LICENSE_KEY` ≥ 16 chars, else **boot fails** |

```mermaid
graph TB
    START(["start: boot"]) --> GATE{"OTEL_EXPORTER_OTLP_ENDPOINT<br/>set?"}
    GATE -->|"unset"| NULL["NullTelemetry:<br/>no SDK objects, nothing emitted"] --> END(["end"])
    GATE -->|"set"| KEY{"license key ≥ 16 chars?"}
    KEY -->|"no"| FAIL["boot fails fast:<br/>named error"] --> END
    KEY -->|"yes"| BUILD["three exporters start over<br/>one shared resource; the app<br/>gets route spans auto-instrumented"]
    BUILD --> WIRE["nine instruments wired,<br/>zap teed to stdout + OTLP"] --> END
```

## Push, not pull

Traces, metrics, logs go to New Relic's OTLP endpoint over HTTP/protobuf + gzip, authenticated with the ingest license key in the `api-key` header. Metrics export every 15 s, delta temporality for counters/histograms, parent-based trace sampling at `OTEL_TRACE_SAMPLE_RATIO`. Resource labels are stamped by the service itself: `service.name`, `service.version`, `deployment.environment` + `deployment.environment.name` (from `ENV_TYPE`). Export is fire-and-forget — a failed batch never becomes a 5xx.

## Metric inventory

Names are a contract — a rename is a dashboard migration, not an edit. Defined in `internal/platform/observability/otel/constants.go`.

| Instrument | Type | Attributes | Counts |
|------------|------|------------|--------|
| `chats_rpc_requests_total` | Counter | `procedure`, `code` | every RPC answered, ok or failed |
| `chats_rpc_errors_total` | Counter | `procedure`, `code` | every non-ok code |
| `chats_rpc_duration_seconds` | Histogram | `procedure` | RPC wall time |
| `chats_cache_operations_total` | Counter | `operation`, `result` | cache reads (hit/miss), writes, invalidations, negative-marker ops (`negative`, `put_negative`, `clear_negative`) |
| `chats_cache_operation_duration_seconds` | Histogram | `operation` | cache operation cost |
| `chats_datastore_operations_total` | Counter | `operation`, `result` | one per repository call |
| `chats_datastore_operation_duration_seconds` | Histogram | `operation` | Mongo call cost |
| `chats_rate_limit_refusals_total` | Counter | `scope` | exhausted burst budgets |
| `chats_validation_rejections_total` | Counter | `field` | rejected payload fields |

Cache faults are absorbed, so the RPC code stays `ok` — the `operation`/`result` labels are how a degrading Redis shows up. Likewise `scope`/`field` pinpoint limiter and validation refusals the code alone cannot.

## Where each record is taken

| Layer | Site | Records |
|-------|------|---------|
| RPC | `internal/handlers/interceptors/telemetry/telemetry.go` | procedure span, answer code |
| Rate limit | `internal/handlers/interceptors/ratelimit/ratelimit.go` | one counter per refusal |
| Validation | `internal/services/chat/chat.go` (`reject`) | rejected field |
| Cache | `internal/services/chat/cache.go` | hit/miss/error, absorbed fault, cost |
| Datastore | `internal/repository/chat/*.go` | outcome class (`ok`/`not_found`/`conflict`/`invalid_cursor`/`unavailable`/`error`), cost |

Telemetry is outermost, so auth and limiter refusals count too. A panic still closes the span and counts as `internal` before re-raising to `gin.Recovery`.

## One RPC, as signals

```mermaid
sequenceDiagram
    autonumber
    participant C as caller
    participant T as telemetry interceptor
    participant S as ChatService
    participant R as repository
    participant O as TelemetryService

    C->>T: RPC
    T->>O: TrackRPC(ctx, procedure) — span opens
    S->>O: RecordCacheOp(op, hit or miss, duration)
    R->>O: RecordDatastoreOp(op, result, duration)
    S->>O: RecordValidationRejection(field) on a bad payload
    T->>O: RecordRPC(procedure, code, duration) — span closes
    O-->>O: batch out to traces / metrics / logs
    note over O: the null build absorbs every one of these calls when no endpoint is set
```

## The seam

```mermaid
classDiagram
    class Telemetry {
        <<interface>>
        +TrackRPC(ctx, procedure) closer
        +RecordRPC(procedure, code, duration)
        +RecordCacheOp(operation, result, duration)
        +RecordDatastoreOp(operation, result, duration)
        +RecordRateLimitRefusal(scope)
        +RecordValidationRejection(field)
        +Shutdown(ctx)
    }
    class TelemetryService
    class NullTelemetry
    Telemetry <|.. TelemetryService
    Telemetry <|.. NullTelemetry
    note for TelemetryService "instruments built once off the adapters' meter and tracer - nine frozen names"
    note for NullTelemetry "same seven methods, zero cost - one code path in every layer"
```

`internal/platform/observability` is the facade. No OTel type crosses it; service packages hold the `Telemetry` interface and never import the SDK.

## Adapters

```mermaid
classDiagram
    class Boot {
        <<function>>
    }
    class Wire {
        <<function>>
    }
    class TracesAdapter {
        -exporter
        -sampler: ParentBased
        -processor: BatchSpanProcessor
        +Start(resource)
        +Shutdown()
    }
    class MetricsAdapter {
        -exporter
        -reader: PeriodicReader 15s
        -temporality: Delta
        +Start(resource)
        +Meter()
        +Shutdown()
    }
    class LogsAdapter {
        -exporter
        -processor: Batch
        +Start(resource)
        +Shutdown()
    }
    class engineInstrumenter
    Boot --> TracesAdapter
    Boot --> MetricsAdapter
    Boot --> LogsAdapter
    Boot ..> engineInstrumenter : otelgin on the engine
    Wire ..> engineInstrumenter : installed only on the wired boot
    note for TracesAdapter "ParentBased(TraceIDRatioBased) · BatchSpanProcessor · 5s flush cap"
    note for MetricsAdapter "delta for counters and histograms, cumulative otherwise"
    note for LogsAdapter "zap tees stdout and the OTLP bridge - stdout stays the JSON contract"
    note for engineInstrumenter "the null boot installs nothing - the engine stays identical"
```

## Traces and logs

`otelgin` frames the HTTP route span (registered before `gin.Recovery` so a panic is bracketed). The Connect handler sits on one wildcard route, so `http.route` reads `/chats.v1.ChatService/*any`; the procedure span from the interceptor carries `rpc.system=connect_rpc`, `rpc.service`, `rpc.method`, and `rpc.connect_rpc.error_code` on failures.

Boot registers the global `TraceContext` propagator and the global tracer provider. The global **meter** provider stays unset on purpose — otelgin would emit its own `http.server.*` metrics and break the nine-instrument inventory.

`zap` is the logger: JSON to stdout (level from `LOG_LEVEL`), teed to the OTLP bridge (`otelzap`) on a wired boot. Request-path records carry `trace_id`/`span_id` from the request context (`observability.FromContext`) so a line joins the trace that produced it on both sinks. Boot and shutdown messages use the plain stdout logger only — they bypass the tee, as they bypassed it under `slog`. The HTTP access/recovery logging is the gin-contrib/zap middleware (health/ready probes skipped); the route span still comes from `otelgin`, registered before it.

## See also

- [Configuration](../getting-started/configuration.md) — OTel keys
- [Testing](../guides/testing.md)
