# Observability

One seam, two realizations (`internal/platform/observability`): `NullTelemetry` (all no-ops) or the OTel service in `otel/`. The gate is the endpoint: empty `OTEL_EXPORTER_OTLP_ENDPOINT` → null; set (with a ≥16-char `NEW_RELIC_LICENSE_KEY`, enforced at config) → traces, metrics, and logs export over OTLP/HTTP to `{endpoint}/v1/traces|metrics|logs` with gzip, the license key in the `api-key` header, and delta temporality on counters/histograms. Instrument names are frozen in `internal/platform/observability/otel/constants.go` — dashboards query those names; a rename is a dashboard migration.

## Instruments

| Instrument | Kind | Labels | Recorded at |
|------------|------|--------|-------------|
| `users_rpc_requests_total` | counter | `procedure`, `code` | telemetry interceptor (every RPC, refusal included) |
| `users_rpc_errors_total` | counter | `procedure`, `code` | same, non-`ok` codes only |
| `users_rpc_duration_seconds` | histogram | `procedure` | same (streaming: whole stream) |
| `users_cache_operations_total` | counter | `operation`, `result` | cached users/sessions/subscriptions/geo readers |
| `users_cache_operation_duration_seconds` | histogram | `operation` | same |
| `users_datastore_operations_total` | counter | `operation`, `result` | pgx tracer on **every** query |
| `users_datastore_operation_duration_seconds` | histogram | `operation` | same |
| `users_rate_limit_refusals_total` | counter | `scope` | rate-limit interceptor |
| `users_auth_refusals_total` | counter | `reason` (`api_key`·`session`) | api-key and session interceptors |
| `users_downstream_requests_total` | counter | `service`, `procedure`, `code` | downstream interceptor (chats/inference), Paddle and geo clients |
| `users_downstream_duration_seconds` | histogram | `service`, `procedure` | same |
| `users_usage_limit_refusals_total` | counter | — | usage gate definitive refusal |
| `users_usage_charges_total` | counter | `premium` | usage charge (successful consume) |
| `users_payment_events_total` | counter | `outcome` | per processed payment event |

Procedure labels are the method leaf (e.g. `GetMe`); datastore `operation` is the sqlc `-- name:` of the query, or `unknown` when the statement carries none (transaction begin/commit in sqlc helpers surface this way). Datastore `result` ∈ `ok|not_found|conflict|unavailable|error` (from pg error codes: no-rows, `23505`, `08*`); cache `result` ∈ `hit|miss|ok|error`.

Cache operations (15): `user_get`, `user_pointer`, `user_negative`, `user_put`, `user_invalidate`, `session_get`, `session_epoch`, `session_negative`, `session_put`, `session_invalidate`, `subscription_get`, `subscription_put`, `subscription_invalidate`, `geo_get`, `geo_put`. Downstream `service` ∈ `chats`, `inference`, `paddle`, `ipgeolocation`; Paddle procedures are its call names (`cancel_subscription`, `get_invoice_url`, …), geo's is `locate`.

## Traces and logs

- **RPC spans**: the telemetry interceptor opens one span per RPC (`rpc.system=connect_rpc`, `rpc.service`, `rpc.method`), closing with an error status + `rpc.connect_rpc.error_code` attribute on non-ok codes; panics record `internal` and re-raise. `otelgin` adds HTTP route spans when wired. The downstream interceptor times outbound chats/inference calls the same way.
- **Logs**: `zap` JSON to stdout always (level from `LOG_LEVEL`); when wired, the same logger is tee'd to the OTLP logs bridge (`otelzap`). Request-path records carry `trace_id`/`span_id` from the request context (`observability.FromContext`) so a line joins the trace that produced it on both sinks. Boot and shutdown messages use the plain stdout logger only — they bypass the tee, as they bypassed it under `slog`. The HTTP access/recovery logging is the gin-contrib/zap middleware (health/ready probes skipped); the route span still comes from `otelgin`, registered before it. Sample ratio (`OTEL_TRACE_SAMPLE_RATIO`, `(0, 1]`) applies to traces only, parent-based.
- **Resource**: `service.name` (default `users`), `service.version` (default `dev`), `deployment.environment` + `deployment.environment.name` (the `ENV_TYPE` flick). Metrics export every 15s; each signal flushes within 5s at shutdown.
- **Never logged**: passwords or hashes, API keys, session ids presented as credentials in refusal paths, OAuth tokens, Paddle API keys, and payment payload bodies (ingest refusals log only `event_id`, `event_type`, and a fixed reason category). Rate-limit logs carry the digest identity (`u:<16-hex>` / `ip:<16-hex>`), never a raw user id or IP. New identity-bearing logs use the same short-digest form.

Telemetry faults never fail a request: recording is fire-and-forget, exporters batch in the background, and the null realization is the default when the gate is off.

```mermaid
graph TB
    START(["start: boot"]) --> GATE{"OTEL_EXPORTER_OTLP_ENDPOINT<br/>set (config already demanded<br/>a license key)"}
    GATE -->|"unset"| NULL["NullTelemetry<br/>every method a no-op"] --> ENDN(["end: dark, zero overhead"])
    GATE -->|"set"| WIRE["OTel service:<br/>traces + metrics + logs exporters,<br/>delta temporality, 15s period"] --> REC{"a signal fires"}
    REC --> RPC["rpc counters + span<br/>(telemetry interceptor)"]
    REC --> DB["datastore op (pgx tracer)"]
    REC --> CACHE["cache op (cache-aside readers)"]
    REC --> DOWN["downstream op<br/>(chats/inference/paddle/geo)"]
    REC --> REF["refusal counters<br/>(auth · rate limit · usage · payment outcomes)"]
    RPC --> OUT["OTLP/HTTP gzip<br/>api-key: New Relic license"]
    DB --> OUT
    CACHE --> OUT
    DOWN --> OUT
    REF --> OUT
    OUT --> ENDW(["end: exported batch-wise; never blocks an RPC"])
```

## See also

- [Configuration](../getting-started/configuration.md) — the gate keys · [Request Flow](request-flow.md) · [Cache](cache.md)
