# Telemetry pipeline: how data reaches New Relic EU

Use this file before charting anything: confirm the signal flows, and know which label values a board or alert can see.

## Paths

| Path | Route |
|---|---|
| Push (default) | services → OTLP `http://otel-collector:4318` → in-stack `otel-collector` → `otlp.eu01.nr-data.net:443` (traces + logs; metrics forwarded in the same stream) |
| Scrape | the same collector polls Prometheus endpoints and forwards them as metrics |
| Direct (exception) | `document-parser`, `payment-webhook`, `chats` ship all three signals straight to EU — their boards use app-emitted metrics only, never scraped exporter data |

Scraped endpoints: web `/api/metrics`, workers `:7001-7003`, postgres/redis/rabbitmq exporters.

- Export auth: `NEW_RELIC_LICENSE_KEY` (ingest key, eu01). `NEW_RELIC_OTLP_ENDPOINT` overrides the endpoint; keep `:443` — port 4318 is blocked on this egress path.
- Fail-open: an empty license key makes the exporter retry and drop; apps keep serving. Telemetry never fails a run.
- Noise control: the collector drops health/metrics spans (filter list in the collector config).

## Labels — who sees what

`deployment.environment` is upserted by the collector from `DEPLOYMENT_ENV` (`${ENV_TYPE:-prod}` in compose); apps also carry it via `OTEL_RESOURCE_ATTRIBUTES`.

| Value | Producer | Visible on |
|---|---|---|
| `prod` | prod stack (`ENV_TYPE=prod`) | prod boards + alerts |
| `floci` | floci stack (collector gets `DEPLOYMENT_ENV=floci`) | prod boards + alerts |
| `dev` | stacks run with `ENV_TYPE=dev` | dev twin boards |
| `loadtest` | load rigs with observability on | nothing — ad-hoc NRQL only |

Alerts always filter `${var.environment}` (`prod`/`floci`), so a load run can never page. Rig data still lands in NR; investigate with raw NRQL. Load-rig details (overlay files, keys) are owned per-service in that service's `infra/` tree — confirm there before relying on them.

## Before adding a widget

1. Confirm the service emits the attribute — its compose env pass-through (`OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`, `OTEL_RESOURCE_ATTRIBUTES`) and its metrics code. Instrument names are owned by the service skill.
2. Confirm the collector does not drop it (span filters above; direct-ship services skip the collector entirely).
3. Query it in New Relic under the right `deployment.environment` before adding the panel.

A widget is only as real as its telemetry.
