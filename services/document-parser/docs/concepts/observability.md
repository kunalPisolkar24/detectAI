# Observability

All three signals (traces, metrics, logs) export over OTLP/HTTP — or none exist. One env var decides: `OTEL_EXPORTER_OTLP_ENDPOINT`. No metrics endpoint. See [Configuration](../getting-started/configuration.md) for the keys.

## Gate

| Endpoint | Boot |
|----------|------|
| unset or blank | `NullObservability` — zero SDK objects, every call a no-op |
| set | full OTel pipeline; requires `NEW_RELIC_LICENSE_KEY` ≥ 16 chars or boot fails |

The gate is the `Settings.otel_exporter_otlp_endpoint` field (blank normalized to `None`). Both builds implement one `Observability` protocol, so call sites never branch.

```mermaid
graph TB
    START(["start: boot"]) --> GATE{"OTEL_EXPORTER_OTLP_ENDPOINT<br/>set?"}
    GATE -->|"unset"| NULL["NullObservability:<br/>no SDK objects,<br/>nothing emitted"] --> END(["end"])
    GATE -->|"set"| KEY{"license key<br/>≥ 16 chars?"}
    KEY -->|"no"| FAIL["boot fails fast:<br/>named error"] --> END
    KEY -->|"yes"| BUILD["three adapters start over<br/>a shared resource; the app gets<br/>its request spans auto-instrumented"]
    BUILD --> SERVICE["ObservabilityService:<br/>six instruments wired"] --> END
```

## Signals

| Signal | Carries | Export |
|--------|---------|--------|
| Traces | auto-instrumented FastAPI request span + child `extraction` span (`mime_type`, `document_size_bytes`) | OTLP/HTTP, gzip, batch processor, 5 s export timeout, parent-based ratio sampler (`OTEL_TRACE_SAMPLE_RATIO`, default 1.0) |
| Metrics | six instruments below | OTLP/HTTP, gzip, 15 s periodic cadence, delta temporality (counters and histogram) |
| Logs | structlog JSON on stdout always; on a wired boot an OTel handler unwraps the event dict to body and attributes (uvicorn loggers: JSON stdout, `propagate=False`) | OTLP/HTTP, gzip, batch processor, 5 s export timeout |

Auth: `api-key: <NEW_RELIC_LICENSE_KEY>` header on every exporter. One shared resource for all signals: `service.name`, `service.version` (unset → `dev`), `deployment.environment` and `deployment.environment.name` (both = plane, `dev`/`prod`). Providers are injected into the service; OTel globals are never touched.

## Metric inventory

Names are contracts — dashboards query them by name. Defined in `app/observability/otel/constants.py`.

Logs on stdout are JSON in both realizations (`app/observability/logger.py`, structlog over stdlib transport): `time`, `level`, `logger`, `msg`, plus `service`/`version`/`environment` once settings resolve, `trace_id`/`span_id` inside a span, and `stacktrace` on exceptions, gated by `LOG_LEVEL`. `app/main.py` configures at INFO with blank identity before settings resolve; the lifespan re-configures with the resolved level and identity. The wired `LogsAdapter` handler unwraps structlog records — event text is the OTLP body, remaining fields become attributes — while plain stdlib records pass through untouched. Uvicorn's loggers get the same JSON stdout handler and stay off the OTel path.

| Instrument | Type | Attributes | Counts |
|------------|------|------------|--------|
| `rejected_uploads_total` | Counter | `reason` | uploads declined before extraction |
| `parsed_documents_total` | Counter | `mime_type`, `status` | successes (`ok`, `truncated`) |
| `extraction_failures_total` | Counter | `mime_type`, `error_type=unreadable_document` | admitted but unreadable |
| `extraction_timeouts_total` | Counter | `mime_type` | deadline breaches (504) |
| `extraction_duration_seconds` | Histogram (unit `s`) | `mime_type`, `status` | every extraction outcome, incl. timeout/unreadable |
| `in_flight_requests` | ObservableGauge | — | requests inside the telemetry bracket |

Timeouts are not also counted as failures — counter sums never double-count.

Vocabularies (`app/observability/types.py`, `StrEnum`): reasons `too_large`, `unsupported_type`, `corrupt`, `malformed`; outcomes `ok`, `truncated`, `timeout`, `unreadable`.

## What each verdict records

`DocumentProcessingService` folds recordings onto the seam as verdicts happen; the handler only maps re-raised verdicts to HTTP.

```mermaid
graph LR
    START(["start: a request reaches a verdict"]) --> V{"verdict"}
    V -->|"401"| NONE["nothing recorded:<br/>the guard short-circuits before<br/>the recording bracket opens"] --> END(["end"])
    V -->|"413 / 415 / 422 before extraction"| REC1["record_rejection(reason)<br/>rejected_uploads_total"] --> END
    V -->|"200 ok / truncated"| REC2["record_extraction(mime, ok or truncated, d)<br/>parsed_documents_total<br/>+ extraction_duration_seconds"] --> END
    V -->|"504"| REC3["record_extraction(mime, timeout, d)<br/>extraction_timeouts_total<br/>+ extraction_duration_seconds"] --> END
    V -->|"422 after extraction"| REC4["record_extraction(mime, unreadable, d)<br/>extraction_failures_total<br/>+ extraction_duration_seconds"] --> END
```

401 has no metric: `APIKeyMiddleware` is outermost, `RequestTelemetryMiddleware` (the bracket) runs inside it. Denied credentials never enter the numbers.

### Before extraction

```mermaid
graph LR
    START(["start: a rule before extraction fires"]) --> CASE{"which rule?"}
    CASE -->|"body over the limit"| A1["too_large"]
    CASE -->|"unknown type"| A2["unsupported_type"]
    CASE -->|"container broken"| A3["corrupt"]
    CASE -->|"malformed multipart"| A4["malformed"]
    A1 --> CO["rejected_uploads_total +1,<br/>one reason attribute"] --> END(["end"])
    A2 --> CO
    A3 --> CO
    A4 --> CO
```

### After extraction

```mermaid
graph LR
    START(["start: an admitted document ends"]) --> CASE{"outcome?"}
    CASE -->|"ok or truncated"| P1["parsed_documents_total +1<br/>one duration sample"]
    CASE -->|"timeout"| P2["extraction_timeouts_total +1<br/>one duration sample"]
    CASE -->|"unreadable"| P3["extraction_failures_total +1<br/>one duration sample"]
    P1 --> END(["end"])
    P2 --> END
    P3 --> END
```

## One request, as signals

```mermaid
sequenceDiagram
    autonumber
    participant R as Route handler
    participant P as Processing service
    participant O as ObservabilityService
    participant T as TracesAdapter
    participant M as MetricsAdapter
    participant L as LogsAdapter

    R->>O: track_request() - transport bracket opens
    O-->>M: in_flight_requests increments
    P->>O: track_extraction(mime, size)
    O-->>T: extraction span opens with attributes
    P->>O: record_extraction(mime, ok, seconds)
    O-->>M: parsed_documents_total increments, duration recorded
    P-->>O: track_extraction() exits - span ends
    R-->>O: track_request() exits - gauge decrements
    O->>T: shutdown - flush traces
    O->>M: shutdown - flush metrics
    O->>L: shutdown - flush logs
```

## Components

Two realizations of one seam, five methods: `track_request()`, `track_extraction()`, `record_rejection()`, `record_extraction()`, `shutdown()`.

```mermaid
classDiagram
    class Observability {
        <<protocol>>
        +track_request()
        +track_extraction(mime_type, size)
        +record_rejection(reason)
        +record_extraction(mime, outcome, seconds)
        +shutdown()
    }
    class ObservabilityService
    class NullObservability
    class TracesAdapter
    class MetricsAdapter
    class LogsAdapter
    Observability <|.. ObservabilityService
    Observability <|.. NullObservability
    ObservabilityService o--> TracesAdapter
    ObservabilityService o--> MetricsAdapter
    ObservabilityService o--> LogsAdapter
    note for ObservabilityService "instruments from the adapters' own providers, never OTel globals"
    note for NullObservability "same methods, zero cost: one code path, everywhere the seam is installed"
```

Each adapter: injected exporter, provider built once in `start()` against the shared resource, 5 s flush cap on drain. A second `start()`, or `provider()`/`meter()` before `start()`, raises `RuntimeError` at boot.

```mermaid
classDiagram
    class TracesAdapter {
        -span_exporter
        -sample_ratio: float
        -provider
        -processor
        +start(resource)
        +provider()
        +shutdown()
    }
    class MetricsAdapter {
        -metric_exporter
        -export_interval_millis: int
        -provider
        +start(resource)
        +meter()
        +shutdown()
    }
    class LogsAdapter {
        -log_exporter
        -provider
        -handler
        -processor
        +start(resource)
        +shutdown()
    }
    note for TracesAdapter "batched spans on a parent-based trace-ratio sampler, 5 s flush cap"
    note for MetricsAdapter "a periodic reader on a 15 s export cadence, delta temporality"
    note for LogsAdapter "handler unwraps structlog records; uvicorn stays off the OTel path"
```

```mermaid
classDiagram
    class ObservabilityService {
        -traces
        -metrics
        -logs
        -in_flight: _InFlight
        -tracer
        -rejections: Counter
        -parsed: Counter
        -failures: Counter
        -timeouts: Counter
        -duration: Histogram
        +track_request()
        +track_extraction(mime_type, size)
        +record_rejection(reason)
        +record_extraction(mime, outcome, seconds)
        +shutdown()
    }
    class _InFlight {
        -lock
        -count
        +begin()
        +end()
        +value()
    }
    ObservabilityService o--> _InFlight : guards the gauge
    note for ObservabilityService "instruments build once over meter/tracer from the adapters"
    note for _InFlight "lock-guarded count; not an event-loop race, but a thawed instance may share nothing"
```

- Brackets are context managers: a raise inside still closes them, so the gauge cannot leak.
- `shutdown()` drains traces → metrics → logs; each adapter flush is guarded and idempotent, and a failed flush does not stop the next one.

Next: [Testing](../guides/testing.md) · [Configuration](../getting-started/configuration.md).
