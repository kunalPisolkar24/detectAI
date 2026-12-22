# Web Dashboard

This page documents the **detectai-web** board: what each page shows and which alerts page the team.

| | |
|---|---|
| Watches | `apps/web` — the Next.js frontend and BFF |
| Service name | `web` |
| Board | `detectai-web`, 2 pages: Web, Logs |
| Dev twin | yes — same pages, ` (dev)` on every title |
| Built from | `dashboards/web/{prod,dev}.tftpl` · `alerts/web.tf` |

## How data gets here

- **All three signals** — pushed over OTLP/HTTP directly to New Relic EU (`https://otlp.eu01.nr-data.net`) by the web service's own OpenTelemetry SDK; there is no collector hop and no scrape endpoint. A blank `OTEL_EXPORTER_OTLP_ENDPOINT` selects the null realization (zero SDK, stdout-only logs).
- **Logs** — pino to stdout, bridged to OTLP when wired (severity text, `module`/`code` fields, trace context attached); stdout alone is not ingested, which is why the `Logs` page exists only on a wired boot.
- **Metrics** — app instruments owned by web (`users_service_calls_total`, `users_service_call_duration_seconds`, `document_parser_calls_total`, `document_parser_duration_seconds`, `auth_failures_total`, `analysis_duration_seconds`) plus Node runtime metrics (`nodejs.eventloop.delay.*`, `nodejs.eventloop.utilization`, `v8js.memory.heap.used`, `v8js.gc.duration`).

## Web — golden signals, routes and dependencies

Is the app up, fast and mostly 2xx — and if not, is it web, the users service, or the model? There is no Infra page; Node runtime metrics are emitted but not charted, like the other services. Datastore and broker saturation lives on the `datastores` board.

| Panel | What it tells you |
|-------|-------------------|
| Requests/min · Server error % · API p95 latency · All-ops p99 latency | The gauge row: throughput, error share, the p95 across API routes only, and the p99 across all routes |
| Latency p50/p95/p99 by route group (Chat/analysis APIs · Auth/session APIs · Accounts APIs · Billing APIs · Pages) | Where the slow tail sits, route by route within each path group, so groups do not share an axis |
| Request rate by path by route group (same five groups) · Responses by status code | Which groups and routes carry the traffic, and the 2xx/4xx/5xx split |
| Slowest paths · Service versions reporting | Full-width tables: the ranked worst routes, and which web version served the traffic |

## Logs — the paper trail

| Panel | What it tells you |
|-------|-------------------|
| Error log stream (latest 100) | Full-width raw errors with `module`/`code` fields and trace ids included |
| Log volume by level · Errors by message | Health drift and the messages that dominate it |
| Recent errors with trace links | One click from error to trace |
| Slow requests over 500 ms | Requests whose spans outlasted the p95 |

## Alerts

| Alert | Fires when | Why you care |
|-------|------------|--------------|
| **Web 5xx share high** | Server-span error share above 2% for 5 minutes | Users are seeing errors |
| **Web p95 latency high** | p95 above 2 s for 10 minutes | The slow tail got fat |

Source: `alerts/web.tf` — both read server spans, which is why the load rig's 4xx scenarios do not page.
