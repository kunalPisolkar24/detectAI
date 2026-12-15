# Observability: the OTel gate, instruments as contract, and recording rules

Use this file for telemetry changes. One env var selects the realization. A blank endpoint means `NullTelemetry` with zero SDK objects and identical call sites.

## Selection and boot

- Return `NullTelemetry` when `OTEL_EXPORTER_OTLP_ENDPOINT` is blank. The null boot installs no otelgin middleware, and its shutdown returns nil.
- Require `NEW_RELIC_LICENSE_KEY` at 16 characters or more when the endpoint is set. `Resolve` enforces the floor; treat a shorter key as a boot failure, not a telemetry downgrade. See [config](config.md).
- Push all three signals over OTLP/HTTP with gzip. Build each URL as the endpoint minus one trailing slash plus `/v1/traces`, `/v1/metrics`, or `/v1/logs`.
- Carry the license key in the `api-key` header. Send no user API key.
- Inject each exporter into its adapter constructor. No adapter builds its own exporter.
- Start each adapter once with the shared resource. A second `start` call errors and fails the boot. Treat a double start as a wiring bug.
- Build one schemaless resource per process. Stamp `service.name` and `service.version` from config (defaults `users`/`dev`). Boot passes `config.DeploymentEnvironment` (the `ENV_TYPE` flick) to the OTel config, so `deployment.environment` and `deployment.environment.name` stamp `dev` or `prod`. Change only via boot wiring, never the resource builder.
- Sample traces with a parent-based ratio sampler at `OTEL_TRACE_SAMPLE_RATIO`. Register the trace-context propagator and the tracer provider globally before any middleware reads them, or inbound `traceparent` headers drop.
- Export metrics on a 15-second periodic reader. Pin delta temporality for counters and histograms; leave other instrument kinds cumulative.

## Contracts

- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Change a name only with the dashboard and alert change in the `iac-observability` stack.
- The fourteen instruments are `users_rpc_requests_total`, `users_rpc_errors_total`, `users_rpc_duration_seconds`, `users_cache_operations_total`, `users_cache_operation_duration_seconds`, `users_datastore_operations_total`, `users_datastore_operation_duration_seconds`, `users_rate_limit_refusals_total`, `users_auth_refusals_total`, `users_downstream_requests_total`, `users_downstream_duration_seconds`, `users_usage_limit_refusals_total`, `users_usage_charges_total`, and `users_payment_events_total`.
- Metric label keys are `procedure` and `code` on RPC instruments, `operation` and `result` on cache and datastore instruments, `scope` on rate-limit refusals, `reason` on auth refusals, `service`, `procedure`, and `code` on downstream instruments, `premium` on usage charges, and `outcome` on payment events. Duration histograms carry `procedure`, `operation`, or `service`+`procedure` only, never the result.
- Span attributes on the procedure span are `rpc.system` (`connect_rpc`), `rpc.service`, `rpc.method`, and, on error, `rpc.connect_rpc.error_code`.
- Cache operation values (`user_get`, `user_pointer`, `user_negative`, `user_put`, `user_invalidate`, `session_get`, `session_epoch`, `session_negative`, `session_put`, `session_invalidate`, `geo_get`, `geo_put`, `subscription_get`, `subscription_put`, `subscription_invalidate`) and datastore operation values — the sqlc query name parsed from each statement's `-- name:` comment, else `unknown` — live in `internal/platform/observability/constants.go` and the pgx tracer. Treat every value as a query contract: rename a value only with the queries that read it.
- Result values are `hit`, `miss`, `ok`, and `error` for cache; `ok`, `not_found` (no-rows), `conflict` (pg 23505), `unavailable` (pg class 08), and `error` for datastore. Auth refusal reasons are `api_key` and `session`. Payment outcomes are `applied`, `stale`, `ignored`, `retried`, and `orphaned`. RPC status is `ok`, `internal`, or the Connect code string.

## Recording matrix

| Event | Recording |
|---|---|
| Every RPC, including inner refusals, unary and streaming | requests counter and duration histogram by `procedure`; errors counter additionally when the code is not `ok` |
| Panic inside the RPC chain | recorded as `internal`, span closed with error status, panic re-raised |
| API-key or session refusal | auth-refusals counter by `reason` |
| Rate-limit refusal | refusals counter by `scope` |
| Cache read, write, or invalidation in the user/session/subscription/geo wrappers | operations counter by `operation` and `result`, plus duration by `operation` |
| Every pgx query | datastore operations counter by sqlc query name and `result`, plus duration by operation |
| Downstream chats/inference call | downstream counter and duration by `service`, `procedure`, `code` |
| Paddle HTTP call | downstream counter and duration under `service=paddle` with the client procedure name |
| Geo lookup | downstream counter and duration under `service=ipgeolocation`, procedure `locate`, code `ok` or `error` |
| Definitive usage-limit refusal | usage-limit-refusals counter, no labels |
| Usage charge after a consume with no store error | usage-charges counter by `premium` |
| Each `ProcessBatch` outcome | payment-events counter by `outcome`, exactly once per processed event |

- The HTTP route span comes from otelgin on a wired boot. The procedure span comes from the telemetry interceptor and carries the attributes above.
- Record at the owning call site: the telemetry interceptors for RPC outcomes, the auth interceptors for refusals, the limiter for refusals, the cache wrappers for cache results, the pgx tracer for datastore results, the downstream client interceptor and the Paddle/geo clients for outbound calls, the usage service for gate verdicts, and `ProcessBatch` for payment outcomes.
- Ingest, sweep, and both cleanups record no payment-event outcome. Only a processed event counts; a duplicate ingest is a datastore operation with no outcome.

## Logs

- A wired boot tees the default slog handler: one JSON handler to stdout, one OTLP bridge handler under the service name. Every slog record reaches both. The null boot sets no default handler.
- Restore a plain JSON stdout handler at telemetry shutdown.
- Route boot and server-shutdown messages through stdlib `log`. Those messages bypass the tee. Put request-path verdict logs in services and interceptors through `slog`.
- Log absorbed cache faults with the operation label and the error. Log rate-limit refusals with the digest identity (`u:`/`ip:` plus the short hash), never a raw user id or client IP from that interceptor.
- Log no secret value, no API key, no session credential, no password or OAuth token, and no payment payload body, at any level.

## What must never fail a request

- Recording calls return no error to the caller. The `Telemetry` interface has no error return on any record method, and `NullTelemetry` no-ops every method.
- Telemetry export faults never reach the handler. A failed export degrades only the signal.
- Boot-time telemetry faults do fail the boot: exporter construction, adapter start, and instrument creation errors stop serving before the port binds.
- Shutdown drains traces, metrics, and logs in that order joined, so every adapter runs even when an earlier drain fails. Each adapter caps its flush at 5s inside the caller's context; the lifecycle drain shares one 5s context across all closers in reverse registration order. See [architecture](architecture.md).
- Clear the started provider before draining. A second shutdown call succeeds with nothing to drain. Shutdown errors log in the lifecycle drain and never change the exit path.

[Back to the briefing](../SKILL.md)
