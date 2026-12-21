# Observability: signal decisions

Use this file for telemetry changes. One env var selects the realization. Unset endpoint means `NullObservability`: zero SDK objects, identical call sites.

## Selection and boot

- `build_observability_service` returns `NullObservability` when `otel_exporter_otlp_endpoint` is `None`.
- A wired boot requires the New Relic ingest license key. `Settings` enforces the 16-character floor. The build function raises `RuntimeError` when the key is `None` despite a set endpoint.
- Build one shared `Resource` per process. Stamp `service.name`, `service.version` (the settings value or `"dev"`), and both deployment-environment labels: `deployment.environment` and `deployment.environment.name` carry the same flick value. Dashboards filter on the stamped labels.
- Inject each exporter into the matching adapter constructor. Set gzip compression on every exporter. Send the license key in the `api-key` header. Build each URL as the endpoint plus the signal path from `observability/otel/constants.py`.

## Adapters

- Start each adapter once with the shared resource. A second `start()` raises `RuntimeError` and fails the boot.
- Inject providers into consumers. `ObservabilityService` builds instruments from `deps.metrics.meter()` and the tracer from `deps.traces.provider()`. Never read the OTel global registry.
- Install FastAPI instrumentation on the traces provider in the wired build. Rebuild `app.middleware_stack` once after instrumentation. Starlette builds the middleware stack lazily inside the lifespan, and the rebuild puts ASGI spans on the serving path.
- Metrics: delta temporality for counters and histograms, 15-second export interval by default, export timeout and shutdown timeout at the shared 5-second flush cap in `observability/adapters/constants.py`.

## Recording rules

- `track_request` brackets the gauge only. No span opens in `track_request`; FastAPI instrumentation owns the request span.
- `track_extraction` opens the `extraction` span. Attributes: `mime_type`, `document_size_bytes`. Both bracket methods are context managers. A raise inside the bracket still closes the bracket.
- Record one rejection with the reason value as the `reason` attribute. Admission records `UNSUPPORTED_TYPE`, `TOO_LARGE`, or `CORRUPT`. The telemetry middleware records the reason carried by `TransportRejection`: `MALFORMED` for a malformed multipart body, `TOO_LARGE` for a body over the upload bound.
- Record extraction by outcome. `OK` and `TRUNCATED` increment the parsed counter with `mime_type` and `status` attributes. `TIMEOUT` increments the timeouts counter with the `mime_type` attribute only. `UNREADABLE` increments the failures counter with `mime_type` and `error_type="unreadable_document"`. Record the duration histogram for every outcome with `mime_type` and `status` attributes.
- A timeout never also increments the failures counter. Counter sums must never double count one document.

## Contracts

- Instrument names, the span name, and attribute keys live in `observability/otel/constants.py`. Treat every value in that file as an external contract. Change a value only with the dashboard and alert change in the `iac-observability` stack. The wired realization (boot, service, constants, OTLP shaping, resource) lives in `observability/otel/`; the seam, null realization, and adapters stay at `observability/` level, mirroring chats.
- `RejectionReason` and `ExtractionOutcome` values in `observability/types.py` land in metric attributes. Rename a value only with the queries that read the value.

## Logs

- `app/main.py` installs the JSON logger (`observability/logger.py`: structlog over stdlib transport, stdlib `JSONRenderer`) at INFO with blank identity before app construction; the lifespan re-configures with `settings.log_level` and the service/version/environment identity after Settings resolve. Both realizations log JSON to stdout; re-configure replaces the marked handler, never stacks or clears foreign handlers.
- Stdout fields: `time`, `level`, `logger`, `msg`, identity fields when known, `trace_id`/`span_id` inside a valid span, `stacktrace` on exceptions. Plain stdlib records (uvicorn, third-party) render through the same foreign pre-chain.
- The wired `LogsAdapter` handler unwraps structlog records: the event text is the OTLP body, remaining fields become attributes, and `exception` becomes `exception.stacktrace`; plain stdlib records pass through. The adapter sets `propagate=False` on the uvicorn loggers, and `configure_logging` gives them the JSON stdout handler — uvicorn logs are JSON on stdout and never reach OTLP.
- Use `structlog.get_logger(__name__)` per module. Log an event string plus keyword fields, never %-args, and never a reserved stdlib `LogRecord` key as a field name. Never log a secret value. Never log extracted text.
- Log boot facts at info level in the lifespan as events with fields: the config plane (`plane`) and the observability realization type (`realization`).

## Shutdown

- Shut down in order: traces, metrics, logs.
- Catch `Exception` per adapter. Log a warning with `exc_info=True`. Continue with the remaining adapters.
- Shutdown is idempotent. Each adapter clears the started reference and tolerates a second call.
- Flush with the shared 5-second cap. Force the flush, then stop the processor. A flush failure must not skip the stop; a live processor keeps retrying against a dead endpoint.

Dashboards, alerts, and the push pipeline belong to the `iac-observability` skill.

[Back to the briefing](../SKILL.md)
