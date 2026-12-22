# Observability: signal decisions

Use this file for telemetry changes. One env var selects the realization. Instrument names, attribute keys, and signal paths live in `app/observability/otel/constants.py` and `app/observability/adapters/constants.py`. Treat every value in those files as an external contract. Read the literals there. The wired realization (boot, service, constants, OTLP shaping, resource) lives in `app/observability/otel/`; the seam, null realization, and adapters stay at `app/observability/` level, mirroring document-parser.

## Selection and boot

- Build returns `NullObservability` with no server interceptor when the OTLP endpoint is unset. The null realization installs zero SDK objects. Imports still load: the package `__init__` imports the service module, and the service module imports the SDK at module level. State the distinction as objects versus imports.
- A wired boot requires the ingest license key. `Settings` enforces the 16-character floor when the endpoint is set. The build function raises `RuntimeError` when the key is `None` despite a set endpoint.
- Build one shared `Resource` per process. Stamp `service.name`, `service.version` (the settings value or `"dev"`), and both deployment-environment labels with the same flick value. Dashboards filter on the stamped labels.
- Inject each exporter into the matching adapter constructor. Set gzip compression on every exporter. Send the license key in the `api-key` header. Build each URL as the endpoint with trailing slashes stripped, plus the signal path.
- Start adapters in order: traces, metrics, logs. A second `start()` on any adapter raises `RuntimeError` and fails the boot.

## Interceptor and filter

- Install the gRPC instrumentation interceptor with the traces provider injected. Never read the OTel global registry for the tracer provider.
- Filter out health and reflection service traffic from the interceptor. Probe traffic stays out of the traffic panels.
- Register the telemetry interceptor before the auth interceptor. See [api](api.md).

## Instruments and gauges

- Build instruments from the metrics adapter meter. The engine-duration histogram records seconds with a `model` attribute carrying the model id.
- The three observable gauges carry no attributes. Read the instrument names in `app/observability/otel/constants.py`.
- The queue-depth gauge counts admitted documents in flight. `track_document` opens only after permit acquisition. The service holds no queue behind the gauge.
- The inflight-chunks gauge adds the batch size on batch entry and subtracts the batch size in a `finally` block.
- The batch-size gauge holds the last batch width. The gauge persists at that value while idle. No code path resets the batch-size gauge to zero.
- Gauge state is lock-guarded. Mutation happens at the `track_document` and `track_batch` call sites on the analysis path. Observation reads happen on the export path.

## Recording rules

- The gRPC instrumentation owns the request span. This service decorates the ambient span. No service code opens a request span.
- `annotate_model` sets model id, model revision, and provider on the ambient span. The analysis path calls `annotate_model` before the draining check and before the capacity check. A shed request still carries its model.
- `mark_failed` sets error status on the ambient span with the reason as the description. Call sites pass the gRPC status name for mapped faults, `UNAUTHENTICATED` for auth denies, and `CANCELLED` for client cancellation. See [api](api.md).
- `track_document` and `track_batch` are context managers. A raise inside either bracket still closes the bracket through `finally`.
- `record_engine_duration` runs per batch in a `finally` block in the analysis path. A failed batch still records duration. See [pipeline](pipeline.md).
- The histogram uses delta temporality. The metrics reader exports on the interval in `app/observability/adapters/constants.py`, default 15 seconds. Export and flush timeouts use the shared 5-second cap in the same file.
- Traces sample with a parent-based sampler over a ratio sampler at the settings ratio.

## Logs

- `app/main.py` installs the JSON logger (`app/observability/logger.py`: structlog over stdlib transport, stdlib `JSONRenderer`) at INFO with blank identity before boot; assembly re-configures with `settings.log_level` and the service/version/environment identity after Settings resolve. Both realizations log JSON to stdout; re-configure replaces the marked handler, never stacks or clears foreign handlers.
- Stdout fields: `time`, `level`, `logger`, `msg`, identity fields when known, `trace_id`/`span_id` inside a valid span, `stacktrace` on exceptions. Plain stdlib records (grpc, huggingface_hub, third-party) render through the same foreign pre-chain.
- The wired `LogsAdapter` handler unwraps structlog records: the event text is the OTLP body, remaining fields become attributes, and `exception` becomes `exception.stacktrace`; plain stdlib records pass through untouched to both sinks. Shutdown removes that handler before flushing.
- Use `structlog.get_logger(__name__)` per module. Log an event string plus keyword fields, never %-args, and never a reserved stdlib `LogRecord` key as a field name. Never log a secret value. Never log submitted text.
- Boot logs the config plane (`plane`) and the observability realization type (`realization`) as events with fields, plus per-model runtime widths and warmup durations. See [architecture](architecture.md).

## Shutdown

- Shut down in order: traces, metrics, logs.
- Catch `Exception` per adapter in the service shutdown. Log a warning with `exc_info=True`. Continue with the remaining adapters.
- Shutdown is idempotent. Each adapter clears the started reference and tolerates a second call.
- Flush with the shared 5-second cap. Traces and logs force the flush, then stop the processor in a `finally` block. A flush failure never skips the stop. Metrics shutdown passes the same cap as the provider timeout.

Dashboards, alerts, and the push pipeline belong to the `iac-observability` skill.

[Back to the briefing](../SKILL.md)
