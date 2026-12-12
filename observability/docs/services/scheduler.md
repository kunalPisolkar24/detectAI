# Scheduler Dashboard

This page documents the **detectai-scheduler** board: what it shows and which alerts page the team.

| | |
|---|---|
| Watches | `services/scheduler` — Go maintenance jobs (session cleanup, payment sweep, payment-events cleanup, payment-events-process) calling the users service, in cron service mode or Lambda via EventBridge |
| Service name | `scheduler` |
| Board | `detectai-scheduler` (prod / floci), 2 pages: Scheduler, Logs |
| Dev twin | yes — same pages, ` (dev)` on every title, filters `deployment.environment = 'dev'` |
| Built from | `dashboards/scheduler/{prod,dev}.tftpl` · `alerts/scheduler.tf` |

## Publish status: built, not yet applied

The board and alert conditions are committed as code and pass the offline gate
(`make fmt init validate test`), but they are **not yet published** to New
Relic. Publishing is deliberately deferred while the stack driver transitions
from tfctl to orbit and the local Floci state ledger is inaccessible: applying
through tfctl now would create resources under state the replacement driver
may not adopt, risking duplicate boards. When publishing resumes, re-read the
driver wiring in `mk/newrelic.mk`, run `make check` (state status + board
audit), recover state by import if the ledger is missing, and only then apply.

Note the scheduler stamps `deployment.environment` itself from `ENV_TYPE`,
which accepts only `dev` or `prod` — so the prod board reads `prod` data and
is empty for Floci-labelled stacks by construction.

## How data gets here

- **Traces, metrics, and logs** — the app's own OTel SDK pushes all three signals directly to New Relic EU over OTLP/HTTP when `OTEL_EXPORTER_OTLP_ENDPOINT` and `NEW_RELIC_LICENSE_KEY` are set; with no endpoint it boots null telemetry and emits nothing. There is no collector hop and no Prometheus endpoint.
- **Job spans** are internal spans named `job` with a `job` attribute — they are deliberately not filtered on `span.kind`, and outcomes come from metrics, not span error status (the span never records an error).
- **Job logs** come from the runner, the one seam both runtimes share: `job completed` (INFO, with the users-service result counters `deleted`, `canceled`, `applied`, `stale`, `ignored`, `retried`, `orphaned`) and `job failed` (ERROR). Both carry `job`, `status`, `duration_ms`, and the trace id.

## Scheduler

| Panel | What it tells you |
|-------|-------------------|
| Runs in window · Error share | Volume and failure share over the selected window — sums, not per-minute rates, because jobs run at cron cadence |
| Job p95 · Downstream failures in window | Slow tail and failed users calls at a glance |
| Executions by job · Outcomes by status | Which jobs ran, and the success/error split over time |
| Job duration p50/p95/p99 | Overall duration shape (unfaceted on purpose: payment-events-process has a far larger time budget than the other jobs and would flatten them on one axis) |
| Failures by job | Which job is failing (`scheduler_job_failures_total`; its `reason` facet is always `api_call`, so it is not charted) |
| Downstream requests by code · Downstream duration by procedure | Users-service outcomes and latency. Two jobs share the `Cleanup` procedure name downstream, so procedure panels merge them — the job-level panels above are the per-job truth |
| Work processed · Payment batch outcomes | Sessions deleted, subscriptions canceled, events applied/orphaned, and the full batch outcome split — from the `job completed` log counters |
| Last run per job | The dead-man's switch: latest run, run count and p95 per job from `job` spans — catches cron or EventBridge silently stopping |
| Job outcomes summary · Service versions reporting | Runs/avg/max duration per job × status; which builds are live |

## Logs

| Panel | What it tells you |
|-------|-------------------|
| Error and warn log stream (latest 100) | Raw `job failed` / telemetry-flush warnings, newest first, with trace links |
| Job completions (latest 100) | One line per successful run with its work counters |
| Log volume by level | Health drift (INFO completions vs ERROR/WARN) |
| Errors by message · Recent errors and warnings | Which failure messages dominate |
| Slow jobs over 10s | `job` spans that outlasted 10 seconds |

## Alerts

| Alert | Fires when | Why you care |
|-------|------------|--------------|
| **Scheduler job failures** | Any run records an error (`scheduler_job_failures_total` above zero) | A maintenance job failed against the users service |
| **Scheduler payment events orphaned** | Any payment event is orphaned during payment-events-process (`orphaned` counter on the completion log above zero) | Events the users service could not apply need attention before they pile up |

Source: `alerts/scheduler.tf`, on the `detectai-scheduler-${environment}`
policy. Both conditions use short durations on purpose: scheduler jobs are
sparse, so a failure is a spike inside one aggregation window, not a sustained
rate. A "job never ran" absence alert is deliberately not included yet — it
needs each job's real cron/EventBridge cadence, which the service leaves unset
until schedules are chosen; the Last run per job panel covers visibility until
then.

Like every board in this stack, the panels are only as real as the telemetry:
confirm the span attribute `job`, the log counter attributes, and histogram
percentiles return data in the NRQL explorer before the first publish.
