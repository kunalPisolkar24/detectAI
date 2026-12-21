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
    BUILD --> WIRE["five instruments wired,<br/>zap teed to stdout + OTLP"] --> END
```

## Push, not pull

Traces, metrics, and logs go to the configured OTLP endpoint (New Relic `otlp.eu01.nr-data.net` in the template = EU) over HTTP/protobuf + gzip, authenticated with the ingest license key in the `api-key` header. `signalURL` appends `/v1/traces`, `/v1/metrics`, `/v1/logs`. Metrics export every 15 s, delta temporality for counters/histograms, parent-based trace sampling at `OTEL_TRACE_SAMPLE_RATIO`. Resource labels are stamped by the service itself: `service.name`, `service.version`, `deployment.environment` + `deployment.environment.name` (both = the `ENV_TYPE` flick). Export is fire-and-forget — a failed batch never fails ingestion.

Flush discipline differs by mode: service mode drains each provider on shutdown (per-adapter 5 s cap, under the boot's 15 s telemetry budget); Lambda mode flushes after every invocation and never shuts down (the container stays warm). The null build's `Flush`/`Shutdown` return nil immediately.

## Metric inventory

Five instruments. Names are frozen (`internal/platform/observability/otel/constants.go`) — dashboards and alerts query them by name; a rename is a migration.

| Instrument | Type | Attributes | Counts |
|------------|------|------------|--------|
| `workers_jobs_total` | Counter | `job`, `status` (`success`/`error`) | every batch handed to the processor |
| `workers_job_duration_seconds` | Histogram | `job`, `status` | batch wall time |
| `workers_job_failures_total` | Counter | `job`, `reason` (`message_failed`) | one increment per batch with ≥1 failed message |
| `workers_downstream_requests_total` | Counter | `procedure`, `code` | every users call: `ok`, `internal`, `unavailable`, `error`, or the Connect code (e.g. `invalid_argument`) |
| `workers_downstream_duration_seconds` | Histogram | `procedure` | users call cost |

`procedure` is the last path segment (`IngestEvent`). `code`: `ok` on 2xx; `unavailable` on transport/read failure; `internal` on encode/build failure or a >1 MiB response; otherwise the Connect `code` parsed from the error body, or `error` when unparseable.

Note `workers_job_failures_total` increments **once per failed batch**, not per failed message — message counts ride the `batch completed` log line.

## Where each record is taken

| Site | Records |
|------|---------|
| Poller `process` / Lambda `handleBatch` | `TrackJob` span, `RecordJob`, `RecordFailure` (when any message failed), `batch completed` log |
| `usersclient.Post` (deferred) | `RecordDownstream(procedure, code, duration)` on every outcome |
| Span `job` | one app span per batch, attribute `job` = consumer name |
| otelgin route spans | service mode only (the router wires them; Lambda has no HTTP surface) |

## One batch, as signals

```mermaid
sequenceDiagram
    autonumber
    participant P as poller / Lambda handler
    participant T as Telemetry seam
    participant C as payments consumer
    participant U as usersclient
    participant O as OTel providers

    P->>T: TrackJob(ctx, "payments")
    T-->>P: traced ctx + span closer
    loop each message
        P->>C: Handle(msgCtx, msg)
        C->>U: Post(IngestEvent)
        U->>T: RecordDownstream(IngestEvent, code, duration)
    end
    P->>T: RecordJob(payments, success|error, elapsed)
    opt any message failed
        P->>T: RecordFailure(payments, message_failed)
    end
    P->>T: span closer()
    alt Lambda
        P->>T: Flush(ctx) - deferred after the invocation (warn on error)
    else service shutdown
        P->>T: Shutdown(ctx) - drain within caps, plain stdout logger restored
    end
    T-->>O: batch out to traces / metrics / logs
    note over T,O: the null build absorbs every one of these calls when no endpoint is set
```

## Logs

- The logger is `zap` JSON to stdout (`internal/platform/observability/logger.go`): an early info-level logger is installed as the global before config resolves, then the wired boot replaces it with the same logger tee'd to stdout **and** the OTLP logs bridge (`otelzap`); the null boot returns the plain stdout logger. Shutdown restores the plain stdout logger as the global. `LOG_LEVEL` (`debug|info|warn|error`, default `info`) sets the level on both.
- Records logged with `observability.FromContext(ctx, logger)` carry `trace_id`/`span_id` when the context has a valid span — on stdout as fields, and on the OTLP record via the bridge.
- The one structured record per batch: `batch completed` (Info) with `consumer`, `status`, `messages`, `succeeded`, `failed`, `duration_ms`. The workers alerts query this line by `message = 'batch completed'` — renaming it is a dashboard migration.
- Never logged: message bodies, secret values, the API key. Drops log `message_id` (plus `event_id` for users rejections); failures log `consumer` + `message_id` + error. A non-UUID `user_id` logs `event_id` only.

## The seam

```mermaid
classDiagram
    class Telemetry {
        <<interface>>
        +TrackJob(ctx, job) closer
        +RecordJob(job, status, duration)
        +RecordFailure(job, reason)
        +RecordDownstream(procedure, code, duration)
        +Flush(ctx)
        +Shutdown(ctx)
    }
    class TelemetryService {
        -serviceName: string
        -traces
        -metrics
        -logs
        -tracer
        -jobs
        -duration
        -failures
        -downstreamRequests
        -downstreamDuration
    }
    class NullTelemetry
    Telemetry <|.. TelemetryService
    Telemetry <|.. NullTelemetry
    note for Telemetry "the one interface poller, handler, boot and usersclient share - no OTel import crosses it"
    note for TelemetryService "the tracer and five instruments build once off the adapters - TrackJob opens the batch span"
    note for NullTelemetry "the disabled boot on an unset endpoint - same six methods, zero cost, one code path everywhere"
```

`internal/platform/observability` is the facade. No OTel type crosses it; service packages hold the `Telemetry` interface and never import the SDK.

### Signal adapters

```mermaid
classDiagram
    class TracesAdapter {
        -exporter
        -sampleRatio: float64
        -provider
        +Start(res)
        +Provider()
        +Flush(ctx)
        +Shutdown(ctx)
    }
    class MetricsAdapter {
        -exporter
        -provider
        +Start(res)
        +Meter()
        +Flush(ctx)
        +Shutdown(ctx)
    }
    class LogsAdapter {
        -exporter
        -provider
        +Start(res)
        +Provider()
        +Flush(ctx)
        +Shutdown(ctx)
    }
    note for TracesAdapter "a batch span processor on a ParentBased trace-ratio sampler"
    note for MetricsAdapter "a periodic reader on the 15s export cadence - DeltaTemporality pins the New Relic wire shape"
    note for LogsAdapter "a batch processor behind the boot's zap tee - stdout keeps its logger and OTLP gains the bridge"
```

Each adapter: `Start` builds its provider once (a second call is an error), `Flush` caps at 5 s, `Shutdown` nils the provider so it cannot double-drain. Queue-side truth (DLQ depth, oldest-message age) is not app-instrumented — CloudWatch/IaC territory ([Queue and Users Contract](../reference/queue-and-users-contract.md)).

## Next

- **[Testing](../guides/testing.md)** — null vs wired boot against an in-process OTLP receiver
- **[Configuration](../getting-started/configuration.md)** — the OTel keys
