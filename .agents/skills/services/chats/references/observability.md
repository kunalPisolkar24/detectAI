# Observability: the OTel gate, instruments as contract, and recording rules

Use this file for telemetry changes. One env var selects the realization. A blank endpoint means `NullTelemetry` with zero SDK objects and identical call sites.

## Selection and boot

- Return `NullTelemetry` when `OTEL_EXPORTER_OTLP_ENDPOINT` is blank. The null boot installs no otelgin middleware, and its shutdown returns nil.
- Require `NEW_RELIC_LICENSE_KEY` at 16 characters or more when the endpoint is set. `Resolve` enforces the floor; treat a shorter key as a boot failure, not a telemetry downgrade. See [config](config.md).
- Push all three signals over OTLP/HTTP with gzip. Build each URL as the endpoint minus one trailing slash plus `/v1/traces`, `/v1/metrics`, or `/v1/logs`.
- Carry the license key in the `api-key` header. Send no user API key.
- Inject each exporter into its adapter constructor. No adapter builds its own exporter.
- Start each adapter once with the shared resource. A second `start` call errors and fails the boot. Treat a double start as a wiring bug.
- Build one schemaless resource per process. Stamp `service.name` and `service.version` from config. Stamp both `deployment.environment` and `deployment.environment.name` with the flick value. Dashboards filter on these keys.
- Sample traces with a parent-based ratio sampler at `OTEL_TRACE_SAMPLE_RATIO`. Register the trace-context propagator and the tracer provider globally before any middleware reads them, or inbound `traceparent` headers drop.
- Export metrics on a 15-second periodic reader. Pin delta temporality for counters and histograms; leave other instrument kinds cumulative.

## Contracts

- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Change a name only with the dashboard and alert change in the `iac-observability` stack.
- The nine instruments are `chats_rpc_requests_total`, `chats_rpc_errors_total`, `chats_rpc_duration_seconds`, `chats_cache_operations_total`, `chats_cache_operation_duration_seconds`, `chats_datastore_operations_total`, `chats_datastore_operation_duration_seconds`, `chats_rate_limit_refusals_total`, and `chats_validation_rejections_total`.
- Metric label keys are `procedure` and `code` on RPC instruments, `operation` and `result` on cache and datastore instruments, `scope` on rate-limit refusals, and `field` on validation rejections. Duration histograms carry `procedure` or `operation` only, never the result.
- Span attributes on the procedure span are `rpc.system` (`connect_rpc`), `rpc.service`, `rpc.method`, and, on error, `rpc.connect_rpc.error_code`.
- Operation values for cache (`chat`, `negative`, `put_negative`, `clear_negative`, `chat_list`, `head`, `put_chat`, `put_chat_list`, `put_head`, `invalidate_meta`, `invalidate_chat`, `invalidate_owner`) and datastore (`create_chat`, `chat`, `chats`, `rename_chat`, `delete_chat`, `save_user_message`, `save_analysis_message`, `chat_history`) live in `internal/platform/observability/constants.go`. Treat every value as a query contract: rename a value only with the queries that read it.
- Result values are `hit`, `miss`, `ok`, and `error` for cache; `ok`, `not_found`, `conflict`, `invalid_cursor`, `unavailable`, and `error` for datastore. RPC status is `ok`, `internal`, or the Connect code string.

## Recording matrix

| Event | Recording |
|---|---|
| Every RPC, including inner refusals | requests counter and duration histogram by `procedure`; errors counter additionally when the code is not `ok` |
| Panic inside the RPC chain | recorded as `internal`, span closed with error status, panic re-raised |
| Rate-limit refusal | refusals counter by `scope` |
| Validation rejection | rejections counter by `field` |
| Cache read | operations counter with `hit`, `miss`, or `error`, plus duration by `operation` |
| Cache write or invalidation | operations counter with `ok` or `error`, plus duration by `operation` |
| Datastore operation | operations counter by `operation` and `result`, plus duration by `operation` |

- The HTTP route span comes from otelgin on a wired boot. The procedure span comes from the telemetry interceptor and carries the attributes above.
- Record at the owning call site: the interceptor for RPC outcomes, the rate-limit interceptor for refusals, the service `reject` path for validation, the service cache helpers for cache results, and the repository recorders for datastore results.

## Logs

- Boot sets a plain JSON slog handler to stdout first. A wired boot then tees it: stdout plus an OTLP bridge under the service name. Every slog record reaches both.
- Restore the plain stdout handler at telemetry shutdown.
- Route boot and server-shutdown messages through stdlib `log`. Those messages bypass the tee. Put request-path verdict logs in the service and interceptors through `slog`.
- Log absorbed cache faults with the operation label and the error. Log rate-limit fail-open warnings and refusals with a short owner hash, never the raw owner id.
- Log no secret value, no API key, and no message content, at any level.

## What must never fail a request

- Recording calls return no error to the caller. The `Telemetry` interface has no error return on any record method, and `NullTelemetry` no-ops every method.
- Telemetry export faults never reach the handler. A failed export degrades only the signal.
- Boot-time telemetry faults do fail the boot: exporter construction, adapter start, and instrument creation errors stop serving before the port binds.
- Shutdown drains traces, metrics, and logs in that order joined, so every adapter runs even when an earlier drain fails. Each adapter caps its flush at 5s inside the caller's context; the lifecycle bounds the whole telemetry drain at 15s.
- Clear the started provider before draining. A second shutdown call succeeds with nothing to drain. Shutdown errors log in the lifecycle drain and never change the exit path.

[Back to the briefing](../SKILL.md)
