# Observability

Logs, traces, and metrics — or nothing. One env var switches the whole build: `OTEL_EXPORTER_OTLP_ENDPOINT`. No metrics endpoint.

## The gate

| Endpoint | Boot |
|----------|------|
| unset | null build — no SDK objects, every `Telemetry` call a no-op |
| set | full OTel pipeline; requires `NEW_RELIC_LICENSE_KEY` ≥ 16 chars or boot fails |

Unset is legitimate (local/dev default when the key is removed). One code path: `NullTelemetry` and the wired service implement the same seam.

```mermaid
graph TB
    START(["start: boot"]) --> GATE{"OTEL_EXPORTER_OTLP_ENDPOINT<br/>set?"}
    GATE -->|"unset"| NULL["null build:<br/>no SDK objects,<br/>nothing emitted"]
    GATE -->|"set"| KEY{"license key<br/>≥ 16 chars?"}
    KEY -->|"no"| FAIL["boot fails fast: named error"]
    KEY -->|"yes"| BUILD["otelgin on the engine,<br/>the eight instruments wired,<br/>push OTLP → New Relic"]
    NULL --> END(["end"])
    FAIL --> END
    BUILD --> END
```

## Push, not pull

The SDK exports traces, metrics, and logs directly to New Relic OTLP (`otlp.eu01.nr-data.net` in the template = EU) — `api-key` header carries the **ingest license key**, never a user API key. HTTP/protobuf, gzip. (`signalURL` appends `/v1/traces`, `/v1/metrics`, `/v1/logs` to the configured endpoint.) Metrics: 15 s periodic export, delta temporality. Traces: parent-based sampler at `OTEL_TRACE_SAMPLE_RATIO`. Resource labels are app-owned (no collector): `service.name`, `service.version`, `deployment.environment` + `deployment.environment.name` (both = the `ENV_TYPE` flick). Export failures cost a batch, never a 5xx. For local dev the endpoint can point at any OTLP/HTTP receiver (e.g. a collector on :4318) with a throwaway license key — boot only demands length ≥ 16.

## Metric inventory

Eight instruments. Names are frozen (`internal/platform/observability/otel/constants.go`) — dashboards query them by name; a rename is a migration.

| Instrument | Type | Attributes | Counts |
|------------|------|------------|--------|
| `payment_webhooks_received_total` | Counter | `event_type` | every accepted (envelope-passed) body |
| `payment_webhooks_unknown_event_type_total` | Counter | — | accepted bodies whose parsed type is blank/`unknown` (defensive; see [Validation](validation.md)) |
| `payment_webhook_signatures_invalid_total` | Counter | — | every 401 |
| `payment_webhook_body_errors_total` | Counter | `reason` (`unreadable`, `too_large`) | every 400/413 |
| `payment_webhook_envelope_rejections_total` | Counter | `reason` (missing fields, comma-joined) | every 422 |
| `payment_webhook_envelope_advisories_total` | Counter | `reason` (`notification_id`, `addressable_id`) | advisory oddities on queued bodies |
| `payment_events_published_total` | Counter | `event_type`, `status` | publish outcomes |
| `payment_events_enqueue_duration_seconds` | Histogram | `status` + `event_type` | publish cost, seconds |

`status` ∈ `success` / `error` / `timeout`; `timeout` is the deadline verdict alone, so counters never double-count. HTTP route/status/latency ride otelgin spans (`http.route`, `http.status_code`).

## What each verdict records

| Verdict | Call | Instruments |
|---------|------|-------------|
| 400 / 413 | `RecordBodyError(reason)` + zap Warn | `payment_webhook_body_errors_total` |
| 401 | `RecordInvalidSignature()` + zap Warn | `payment_webhook_signatures_invalid_total` |
| 422 | `RecordEnvelopeRejection(reason)` + zap Warn | `payment_webhook_envelope_rejections_total` |
| accepted, advisory | `RecordEnvelopeAdvisory(reason)` ×n | `payment_webhook_envelope_advisories_total` |
| accepted | `RecordReceived(eventType)` (+ unknown counter) | received (+ unknown) |
| publish success / fault / deadline | `RecordPublish(eventType, status, d)` | published + duration (`success`/`error`/`timeout`) |

Accepted bodies also open app span `process` (attributes `event_type`, `event_id`) under the otelgin route span. A 500 publish fault logs at Error; 503s log nothing in the handler. Secrets, signature values, and bodies are never logged.

`zap` is the logger: JSON to stdout (level from `LOG_LEVEL`), teed to the OTLP bridge (`otelzap`) on a wired boot. Request-path records carry `trace_id`/`span_id` from the request context (`observability.FromContext`) so a line joins the trace that produced it on both sinks. Boot and shutdown messages use the plain stdout logger only — they bypass the tee. The HTTP access/recovery logging is the gin-contrib/zap middleware (health/ready probes skipped); the route span still comes from `otelgin`, registered before it.

## Signals for one delivery

```mermaid
sequenceDiagram
    autonumber
    participant H as the paddle handler
    participant T as the wired seam
    participant M as the boot
    note over H,T: the same calls on NullTelemetry are zero-cost no-ops
    H->>T: RecordReceived(type) and RecordUnknownEventType() when blank
    H->>T: RecordEnvelopeAdvisory(reason) per advisory
    H->>T: TrackProcessing(ctx, type, eventID)
    T-->>H: a request context and the span closer
    note over H,T: the closer is deferred - the app span ends when the handler returns
    H->>H: the one timed enqueue
    H->>T: RecordPublish(type, status, elapsed)
    opt any rejected verdict instead - 400, 413, 401, or 422
        H->>T: RecordBodyError - RecordInvalidSignature - or RecordEnvelopeRejection
    end
    M->>T: Shutdown after the drain
    T-->>T: traces, then metrics, then logs - each within the 5 s cap
    T-->>M: a leftover drain error or nil
    note over T,M: Shutdown also restores the plain stdout zap logger
```

Boot wraps shutdown in a 15 s context (`telemetryBudget`); each adapter additionally caps its own flush at 5 s and nils its provider so it cannot double-drain. A second `Start` is an error, not a no-op.

Queue-side truth (DLQ depth, oldest-message age) is not app-instrumented — CloudWatch/IaC territory ([Delivery](delivery.md)).

## Layout

- `internal/platform/observability/` — seam (`interfaces.go`), vocabularies (`constants.go`: `Reason`, `AdvisoryReason`, `PublishStatus`), `null.go`, `Wire` (`observability.go`), the zap logger (`logger.go`: stdout JSON core, OTLP tee, `FromContext` trace fields).
- `internal/platform/observability/otel/` — `boot.go` (exporters, zap tee to stdout+OTLP), `service.go` (instruments + recording methods), `constants.go` (frozen names), `resource.go`, `otlp.go`.
- `internal/platform/observability/adapters/` — one provider per signal (`traces.go`, `metrics.go`, `logs.go`): built once in `Start`, 5 s flush cap in `Shutdown`.

### The seam

```mermaid
classDiagram
    class Telemetry {
        <<interface>>
        +TrackProcessing(ctx, eventType, eventID)
        +RecordBodyError(reason)
        +RecordInvalidSignature()
        +RecordEnvelopeRejection(reason)
        +RecordEnvelopeAdvisory(reason)
        +RecordReceived(eventType)
        +RecordUnknownEventType()
        +RecordPublish(eventType, status, duration)
        +Shutdown(ctx)
    }
    class Reason {
        +ReasonUnreadable
        +ReasonTooLarge
    }
    class AdvisoryReason {
        +AdvisoryNotificationID
        +AdvisoryAddressableID
    }
    class PublishStatus {
        +PublishSuccess
        +PublishError
        +PublishTimeout
    }
    class TelemetryService {
        -serviceName: string
        -traces
        -metrics
        -logs
        -tracer
        -received
        -published
        -invalidSignatures
        -unknownEventType
        -bodyErrors
        -envelopeRejections
        -envelopeAdvisories
        -enqueueDuration
    }
    class NullTelemetry
    Telemetry <|.. TelemetryService
    Telemetry <|.. NullTelemetry
    note for Telemetry "the one interface the handler, the router, and the boot share - no OTel import crosses it"
    note for Reason "the attribute vocabulary of payment_webhook_body_errors_total - reasons read unreadable and too_large"
    note for AdvisoryReason "the advisory vocabulary - notification_id and addressable_id count, never reject"
    note for PublishStatus "partitions the publish counter and the duration histogram - timeout is the deadline verdict alone, so sums never double count"
    note for TelemetryService "the tracer and eight instruments build once off the wired meter - RecordPublish adds to the counter and records the histogram under one label set"
    note for NullTelemetry "the disabled boot - same nine methods, zero cost, no endpoint branches anywhere"
```

### Signal adapters

```mermaid
classDiagram
    class TracesAdapter {
        -exporter
        -sampleRatio: float64
        -provider
        +Start(res)
        +Provider()
        +Shutdown(ctx)
    }
    class MetricsAdapter {
        -exporter
        -provider
        +Start(res)
        +Meter()
        +Shutdown(ctx)
    }
    class LogsAdapter {
        -exporter
        -provider
        +Start(res)
        +Provider()
        +Shutdown(ctx)
    }
    note for TracesAdapter "a batch span processor on a ParentBased trace-ratio sampler"
    note for MetricsAdapter "a periodic reader on the 15 s export cadence - Meter feeds the seam's instruments, DeltaTemporality keeps the New Relic wire position"
    note for LogsAdapter "a batch processor behind the boot's zap tee - stdout keeps its JSON core and OTLP gains the bridge"
```

## Next

- **[Testing](../guides/testing.md)** — boot gate and wire shapes against an in-process OTLP receiver
- **[Configuration](../getting-started/configuration.md)** — the OTel keys
