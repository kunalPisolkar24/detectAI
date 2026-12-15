# Users Dashboard

This page documents the **detectai-users** board: what each page shows and which alert pages the team.

| | |
|---|---|
| Watches | `services/users` — ConnectRPC identity, session, profile, payments and payment-worker service, plus the chats/inference pass-through facades |
| Service names | `users` |
| Board | `detectai-users`, 3 pages: Users, Payments, Logs |
| Dev twin | yes — same pages, ` (dev)` on every title, filters `deployment.environment = 'dev'` |
| Built from | `dashboards/users/{prod,dev}.tftpl` · `alerts/users.tf` |

## How data gets here

All three signals are pushed **directly from the service to New Relic EU** over OTLP/HTTP. There is no collector hop, no Prometheus endpoint and no exporter sidecar for this service — the app owns `service.name`, `service.version` and `deployment.environment` (`prod`/`dev`, from the `ENV_TYPE` flick through the boot wiring). See `services/users/internal/platform/observability/otel/constants.go` for the frozen instrument names; a rename there is a dashboard/alert migration.

A panel only has data when the users process boots with `OTEL_EXPORTER_OTLP_ENDPOINT` and `NEW_RELIC_LICENSE_KEY` set. Without the endpoint the service uses its null telemetry build and emits nothing — an empty board is an unconfigured service, not a broken board.

## Users

| Panel | What it tells you |
|-------|-------------------|
| RPC/min · Error share | Load and failure share. Both come from ConnectRPC spans (`rpc.system = 'connect_rpc'`); procedure spans are internal spans, so they are **not** filtered on `span.kind`. |
| RPC p95 / p99 all ops | User latency, from span `duration.ms` |
| Avg cache read / write latency · Avg DB read / write latency · DB read / write ops/min | Dependency cost split by read vs write operations: the 15 cache operations (`*_get`/`*_pointer`/`*_negative`/`*_epoch` reads vs `*_put`/`*_invalidate` writes) and the 43 sqlc datastore queries (19 reads — `Get*`/`List*`/`Count*` — vs 24 writes). Fault counts are not gauged here: absorbed Redis faults and Postgres `unavailable` results live in the by-result charts below and the datastore-unavailable alert |
| Auth refusals/min · Rate-limit refusals/min | Counted refusals by the auth interceptors (`reason` = `api_key`/`session`) and the limiter (`scope` = `read`/`write`) |
| RPC throughput - auth / session and usage / worker / payments / facades | Throughput per domain — `users_rpc_requests_total` faceted by bare `procedure`, filtered per chart. The worker chart's `Cleanup` series merges `UserService.Cleanup` with `PaymentWorkerService.Cleanup` (one metric label); the Payments-page worker panels use spans and do not |
| RPC latency p50/p95/p99 | Full RPC latency shape from span `duration.ms` |
| Cache latency read vs write · Datastore latency read vs write | Average operation latency split by read vs write — the chart form of the latency gauges |
| RPC errors by code | Which Connect code is failing (`not_found`, `unauthenticated`, `internal`, …) |
| Cache / datastore operations by result | Hit/miss/ok/error split for Redis; ok/not_found/conflict/unavailable/error for Postgres |
| Downstream duration p50/p95/p99 by service | Cost of the chats, inference, Paddle and geo-IP calls the facades and payment reads make |
| Auth and rate-limit refusals by reason and scope | The split behind the refusal gauges: `api_key` vs `session`, `read` vs `write` |
| Usage charges and limit refusals | Daily-limit gate activity: charges split by `premium`, plus definitive limit refusals |
| Slowest RPCs | Ranked worst procedures by `rpc.service` + `rpc.method` average/max/p95 latency |
| Service versions reporting | Which build is live |

Charts on this page are `viz.area` with smooth interpolation and gradient fill, at most two per row; gauges run four-up.

## Payments

| Panel | What it tells you |
|-------|-------------------|
| Payment events/min · Applied/min · Stale + retried/min | `ProcessBatch` throughput by outcome — `users_payment_events_total` faceted by `outcome` |
| Orphaned/min | Events the service could not apply (`outcome = 'orphaned'`) — the count that pages |
| Payment outcomes by outcome | The full outcome distribution over time: applied, stale, ignored, retried, orphaned |
| Worker RPC throughput / p95 by procedure | `PaymentWorkerService` (`IngestEvent`, `ProcessBatch`, `Sweep`, `Cleanup`) as seen on spans, faceted by `rpc.method` under `rpc.service = 'users.v1.PaymentWorkerService'`. Spans, not the metric `procedure` label: metric `Cleanup` merges `UserService.Cleanup` and `PaymentWorkerService.Cleanup` into one series |
| Paddle duration p50/p95/p99 | Paddle API call cost behind subscription reads and mutations (`service = 'paddle'`) |

Ingest, sweep and both cleanups record no payment-event outcome — only a processed event counts, exactly once per event.

## Logs

| Panel | What it tells you |
|-------|-------------------|
| Error and warn stream | Latest 100 ERROR/WARN records with `trace.id`, so a line links into its trace |
| Log volume by level | Overall logging shape |
| Errors by message | Top repeated failure messages over time |
| Recent errors and warnings | Grouped samples with a trace link |
| Slow RPCs over 500ms | ConnectRPC spans that took longer than 500 ms |

Only proven fields are selected (`timestamp`, `severity.text`, `message`, `trace.id`); method and code live on spans and metrics, not logs.

## Alerts

| Alert | Fires when | Why you care |
|-------|------------|--------------|
| **Users RPC error share high** | More than 2% of ConnectRPC spans carry an error status for 10 minutes | The service-wide failure signal, mirroring the chats condition |
| **Users payment events orphaned** | Any `ProcessBatch` outcome is `orphaned` (`users_payment_events_total` above zero for 3 minutes) | Events the service could not apply need attention before they pile up |
| **Users datastore unavailable** | `result = 'unavailable'` datastore operations above 1/min for 5 minutes | Postgres connection-class failures: Postgres writes first, so this is RPCs failing, not a cache degradation. Starting threshold — tune after the first live week |

Source: `alerts/users.tf` — three conditions on the `users` alert policy, filtered on `deployment.environment = '${var.environment}'` so a load-test run never pages.

## Known limitations

- On the floci plane the observability root applies with `environment = 'floci'`, which direct-push services do not stamp (users stamps `dev`/`prod`). The prod board populates on the aws/prod application — the same behaviour as the chats board.
- The usage charges panel facets by the boolean `premium` attribute; verify the split renders after first publish. If New Relic buckets it unexpectedly, the fallback is two `WHERE premium = true/false` series.
- Span panels depend on `OTEL_TRACE_SAMPLE_RATIO`; below 1.0 the p95/p99 and slowest-RPC panels thin out.
