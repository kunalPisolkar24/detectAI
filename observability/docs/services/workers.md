# Workers Dashboard

This page documents the **detectai-workers** board: what it shows and which alerts page the team.

| | |
|---|---|
| Watches | `services/workers` — the Go payments consumer: SQS `payment_events.fifo` deliveries ingested into the users service (`PaymentService.IngestEvent`), as a long-poll service or a Lambda SQS handler |
| Service name | `workers` |
| Board | `detectai-workers` (prod / floci), 2 pages: Workers, Logs |
| Dev twin | yes — same pages, ` (dev)` on every title, filters `deployment.environment = 'dev'` |
| Built from | `dashboards/workers/{prod,dev}.tftpl` · `alerts/workers.tf` |

## Publish status: built, not yet applied

The board and alert conditions pass the offline gate (`make fmt init validate
test`) but are **not yet published** to New Relic. Publishing is deferred while
the stack driver transitions from tfctl to orbit (the tfctl stack declaration
has been removed) and the Floci state ledger is inaccessible. When publishing
resumes, re-read the driver wiring under `mk/`, run the equivalent of `check`
(state status + board audit), recover state by import if the ledger is missing,
and only then apply. See the scheduler tour for the same note.

This board replaces the previous 8-page board, which charted the retired
TypeScript workers (`worker-analytics`, `worker-cron`, `worker-payments`,
RabbitMQ, collector-scraped Prometheus). Those deployables and their telemetry
no longer exist; the subscription sweeper those pages described now runs as the
scheduler service's `payment-sweep` job.

## How data gets here

- **Traces, metrics, and logs** — the app's own OTel SDK pushes all three signals directly to New Relic EU over OTLP/HTTP when `OTEL_EXPORTER_OTLP_ENDPOINT` and `NEW_RELIC_LICENSE_KEY` are set; with no endpoint it boots null telemetry and emits nothing. There is no collector hop, no Prometheus endpoint, and no exporter sidecar for this service.
- **Batch spans** are internal spans named `job` with a `job` attribute (`payments`), one per batch in both runtimes — deliberately not filtered on `span.kind`, and outcomes come from metrics, not span error status.
- **Batch logs** come from the two batch sites (the queue poller and the Lambda handler): `batch completed` (INFO, `consumer`, `status`, `messages`, `succeeded`, `failed`, `duration_ms`, trace-linked). Per-message failures are `processor: message failed` warnings with `message_id`.
- The service stamps `deployment.environment` itself from `ENV_TYPE`, which accepts only `dev` or `prod` — the prod board is empty for Floci-labelled stacks by construction.

## Workers

| Panel | What it tells you |
|-------|-------------------|
| Batches in window · Batch p95 | Batch volume over the window and the slow tail of batch durations |
| Error share · Downstream failures in window | Failed-batch share (`workers_job_failures_total` / `workers_jobs_total`) and failed users ingest calls |
| Batches by outcome | Success/error split per batch — a batch is `error` if any message failed |
| Messages succeeded vs failed | True per-message throughput and failure count, from the batch-completed log counters |
| Batch duration p50/p95/p99 | How long batches take, end to end |
| Downstream duration p50/p95/p99 by procedure | Users `IngestEvent` latency (the only downstream procedure today) |
| Downstream requests by code | Per-message ingest outcomes — the failure taxonomy (`ok`, `unavailable`, Connect codes) |
| Last batch per job | Latest batch, batch count and p95 from `job` spans — catches the consumer silently stopping |
| Batch outcomes summary · Service versions reporting | Batches and avg/max duration per job × status; which builds are live |

Deliberately absent: per-job faceting (one consumer — `job=payments` is a constant), the failures `reason` facet (always `message_failed`), and runtime/container panels (the service runs as Lambda/a single Go binary with no scrape endpoint).

## Logs

| Panel | What it tells you |
|-------|-------------------|
| Error and warn log stream (latest 100) | Warnings first — nearly everything this service logs is WARN (`processor: message failed`, queue receive/delete failures) |
| Batch completions (latest 100) | One line per batch with message counts |
| Log volume by level | INFO completions vs WARN drift |
| Warnings and errors by message · Recent warnings and errors | Which failure messages dominate, with trace links |

## Alerts

| Alert | Fires when | Why you care |
|-------|------------|--------------|
| **Workers job failures** | Any batch records a failed message (`workers_job_failures_total` above zero) | Payment events are failing to ingest into users |
| **Workers message failure share high** | Failed messages exceed 10% (warning) / 25% (critical) of all messages across completed batches for 5 minutes | A partial outage is eating a share of deliveries even if some batches succeed |

Source: `alerts/workers.tf`, on the `detectai-workers-${environment}` policy.
A separate downstream-unavailable condition is deliberately omitted: a users
outage fails messages, which already fires the first alert; the by-code panel
is the diagnosis path. Both conditions use short durations because batches are
sparse at low load.

As everywhere in this stack, confirm the metric names, the `job` span
attribute, the log counter attributes (`succeeded`, `failed`), and histogram
percentiles in the NRQL explorer before the first publish.
