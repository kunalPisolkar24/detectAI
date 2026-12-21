# Observability

Logs, traces, and metrics — or nothing. One env var switches the whole build: `OTEL_EXPORTER_OTLP_ENDPOINT`. No metrics endpoint. Instrument names are frozen in `internal/platform/observability/otel/constants.go` — dashboards query them by name; a rename is a migration.

## The gate

| Endpoint | Boot |
|----------|------|
| unset | null build — no SDK objects, every `Telemetry` call a no-op (zap JSON to stdout still runs) |
| set | full OTel pipeline; requires `NEW_RELIC_LICENSE_KEY` ≥ 16 chars or boot fails |

```mermaid
graph TB
    START(["start: boot"]) --> GATE{"OTEL_EXPORTER_OTLP_ENDPOINT<br/>set?"}
    GATE -->|"unset"| NULL["null build:<br/>no SDK objects,<br/>nothing emitted"]
    GATE -->|"set"| KEY{"license key<br/>≥ 16 chars?"}
    KEY -->|"no"| FAIL["boot fails fast: named error"]
    KEY -->|"yes"| BUILD["three OTLP/HTTP push exporters<br/>(traces, metrics, logs),<br/>the five instruments wired"]
    NULL --> END(["end"])
    FAIL --> END
    BUILD --> END
```

## Push, not pull

The SDK exports traces, metrics, and logs directly to New Relic OTLP (`otlp.eu01.nr-data.net` in the template = EU) — the `api-key` header carries the **ingest license key**. HTTP/protobuf, gzip; the signal path (`/v1/traces`, `/v1/metrics`, `/v1/logs`) is appended to the configured endpoint. Metrics: 15 s periodic export, delta temporality for counters and histograms. Traces: parent-based sampler at `OTEL_TRACE_SAMPLE_RATIO`. Logs: batch processor behind the zap tee — every record goes to stdout **and** the OTLP bridge (`otelzap`), so `job completed` rows are queryable either way. The logger is `zap` JSON to stdout (`internal/platform/observability/logger.go`): an early info-level logger is installed as the global before config resolves, then the wired boot replaces it with the same logger tee'd to stdout **and** the OTLP logs bridge; the null boot returns the plain stdout logger. Shutdown restores the plain stdout logger as the global. `LOG_LEVEL` (`debug|info|warn|error`, default `info`) sets the level on both. Records logged with `observability.FromContext(ctx, logger)` — the runner's per-job records — carry `trace_id`/`span_id` when the context has a valid span, on stdout as fields and on the OTLP record via the bridge.

Resource labels are app-owned (hand-spelled keys): `service.name`, `service.version`, `deployment.environment` + `deployment.environment.name` (both = the `ENV_TYPE` flick). Export failures cost a batch, never a job result.

## Metric inventory

Five instruments, all recorded by the runner or the client:

| Instrument | Type | Attributes | Counts |
|------------|------|------------|--------|
| `scheduler_jobs_total` | Counter | `job`, `status` (`success`/`error`) | every runner execution of a known job |
| `scheduler_job_duration_seconds` | Histogram | `job`, `status` | execution cost, seconds |
| `scheduler_job_failures_total` | Counter | `job`, `reason` | failed executions; the only reason today is `api_call` |
| `scheduler_downstream_requests_total` | Counter | `procedure`, `code` | every `Post` attempt (see codes below) |
| `scheduler_downstream_duration_seconds` | Histogram | `procedure` | downstream cost, seconds |

`procedure` is the last path segment (`Cleanup`, `Sweep`, `ProcessBatch`) — note both cleanup jobs report procedure `Cleanup`. `code` is `ok`, `internal` (encode/build/oversized), `unavailable` (transport/read), `error` (non-2xx without a Connect `code`), or the Connect code from the error body.

## What each run records

| Event | Calls | Visible as |
|-------|-------|------------|
| run starts | `TrackJob(ctx, name)` | span `job` with attribute `job` |
| run succeeds | `RecordJob(name, success, d)` + info log | jobs + duration metrics; `job completed` log |
| run fails | `RecordFailure(name, api_call)`, `RecordJob(name, error, d)` + error log | failures + jobs/duration metrics; `job failed` log |
| users call settles | `RecordDownstream(procedure, code, d)` (deferred in `Post`) | downstream metrics |
| HTTP probe (service mode) | otelgin middleware via `Wire` | route spans on `/api/v1/*` |

Per-run logs (zap JSON, always on):

- success: `job completed`, `job`, `status: success`, `duration_ms`, and all seven counters — `deleted`, `canceled`, `applied`, `stale`, `ignored`, `retried`, `orphaned` (zeros included; each job fills only its endpoint's fields).
- failure: `job failed`, `job`, `status: error`, `duration_ms`, `error`.

The API key is never logged. Probe handlers record nothing beyond the otelgin route span.

## Signals for one run

```mermaid
sequenceDiagram
    autonumber
    participant R as runner
    participant T as the wired seam
    participant C as usersclient

    R->>T: TrackJob(ctx, name)
    T-->>R: a request context and the span closer
    note over R,T: the closer is deferred - the job span ends when Run returns
    R->>C: Post(ctx, path, body)
    C->>T: RecordDownstream(procedure, code, elapsed) — deferred
    opt run failed
        R->>T: RecordFailure(name, api_call)
    end
    R->>T: RecordJob(name, status, elapsed)
    note over R,T: the same calls on NullTelemetry are zero-cost no-ops
```

## Flush and shutdown

- **Lambda mode:** the handler defers `Flush(ctx)` after every invocation — traces, metrics, and logs force-flushed (each capped at 5 s), errors joined and warn-logged, never returned. The process stays warm; no shutdown follows.
- **Service mode:** `BootObservability` registers `Shutdown` on the boot `Lifecycle` under a 15 s budget. Each signal adapter additionally caps its own drain at 5 s. Shutdown also restores the plain stdout zap logger as the global.

Starting a signal provider twice is a wiring error, not a no-op.

## Layout

- `internal/platform/observability/` — seam (`interfaces.go`), vocabularies (`constants.go`), `null.go`, `Wire` (`observability.go`), zap logger (`logger.go`: `NewLogger`, `FromContext`).
- `internal/platform/observability/otel/` — `boot.go` (exporters, zap tee), `service.go` (instruments + recording methods), `constants.go` (frozen names), `resource.go`, `otlp.go`.
- `internal/platform/observability/adapters/` — one provider per signal (`traces.go`, `metrics.go`, `logs.go`): built once in `Start`, 5 s flush cap in `Shutdown`.

### The seam

```mermaid
classDiagram
    class Telemetry {
        <<interface>>
        +TrackJob(ctx, job)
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
    class JobStatus {
        +success
        +error
    }
    class DownstreamCode {
        +ok
        +internal
        +unavailable
        +error
        +(Connect code from the error body)
    }
    Telemetry <|.. TelemetryService : the wired boot
    Telemetry <|.. NullTelemetry : the disabled boot
    TelemetryService o--> JobStatus
    TelemetryService o--> DownstreamCode
    note for Telemetry "no OTel import crosses this seam - six methods, both realizations"
    note for TelemetryService "the five instruments are built once off the adapters in newTelemetryService"
    note for NullTelemetry "the disabled boot on an unset endpoint - every call a no-op, one code path everywhere"
```

Dashboards and alerts querying these names live under `iac/observability` (read-only here).
