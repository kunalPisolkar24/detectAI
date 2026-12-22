# Jobs and Users Contract

The catalogue of the four jobs: trigger, the one users Connect JSON call each makes, timeout, and failure semantics. Behaviour around the call: [Jobs and Scheduling](../concepts/jobs-and-scheduling.md). Config keys behind every field: [Configuration](../getting-started/configuration.md).

## Catalogue

| Job | Trigger | Users call (POST) | Timeout |
|-----|---------|-------------------|---------|
| `session-cleanup` | `SESSION_CLEANUP_SPEC` (cron) or Lambda `{"job":"session-cleanup"}` | `/users.v1.UserService/Cleanup` | `JOB_TIMEOUT` |
| `payment-sweep` | `PAYMENT_SWEEP_SPEC` or `{"job":"payment-sweep"}` | `/users.v1.PaymentWorkerService/Sweep` | `JOB_TIMEOUT` |
| `payment-events-cleanup` | `PAYMENT_EVENTS_CLEANUP_SPEC` or `{"job":"payment-events-cleanup"}` | `/users.v1.PaymentWorkerService/Cleanup` | `JOB_TIMEOUT` |
| `payment-events-process` | `PAYMENT_BATCH_SPEC` or `{"job":"payment-events-process"}` | `/users.v1.PaymentWorkerService/ProcessBatch` | `PAYMENT_BATCH_TIMEOUT` |

## Wire shape (all four)

One `usersclient.Post` per execution. URL is `USERS_BASE_URL` + path (trailing slash on the base trimmed at boot). Headers:

| Header | Value |
|--------|-------|
| `x-api-key` | `USERS_API_KEY` (must equal the users service `API_KEY`) |
| `Connect-Protocol-Version` | `1` |
| `Content-Type` | `application/json` |

No `http.Client` timeout — the runner's per-job context is the only deadline. Transport reuses connections (`MaxIdleConnsPerHost=4`) across invocations. Response bodies are capped at 1 MiB; error detail is truncated to 256 bytes.

## Per job

### `session-cleanup` → `UserService.Cleanup`

| | |
|---|---|
| Request | `{"batchLimit": SESSION_CLEANUP_BATCH_LIMIT}` (default 1000) |
| Response | `{"deleted": n}` → `Result.Deleted` |
| Purpose | delete expired and long-revoked sessions in users |

### `payment-sweep` → `PaymentWorkerService.Sweep`

| | |
|---|---|
| Request | `{"environment": PADDLE_ENVIRONMENT, "batchLimit": PAYMENT_SWEEP_BATCH_LIMIT, "sweepTime": <now, UTC, RFC3339Nano>}` (defaults: `sandbox`, 1000) |
| Response | `{"canceled": n}` → `Result.Canceled` |
| Purpose | cancel subscriptions whose current period has ended; `environment` must match the users service environment |

### `payment-events-cleanup` → `PaymentWorkerService.Cleanup`

| | |
|---|---|
| Request | `{"olderThan": <PAYMENT_EVENTS_OLDER_THAN as proto duration>, "batchLimit": PAYMENT_EVENTS_CLEANUP_BATCH_LIMIT}` (defaults: `168h` → `"604800s"`, 1000) |
| Response | `{"deleted": n}` → `Result.Deleted` |
| Purpose | delete processed payment events past the retention window |

Durations render in protojson canonical form (`120s`, `1.5s`, `0s`).

### `payment-events-process` → `PaymentWorkerService.ProcessBatch`

| | |
|---|---|
| Request | `{"batchLimit": PAYMENT_BATCH_LIMIT, "lease": <PAYMENT_BATCH_LEASE as proto duration>}` (defaults: 100, `"120s"`) |
| Response | `{"applied","stale","ignored","retried","orphaned": n}` → the five `Result` counters |
| Purpose | claim and process one batch of payment events |

`PAYMENT_BATCH_TIMEOUT` must be shorter than `PAYMENT_BATCH_LEASE` (boot-enforced) so claimed events are not reclaimed mid-call by the users side.

## Failure semantics

| Layer | Failure | Outcome |
|-------|---------|---------|
| Runner | unknown job name | `runner: unknown job %q`, before any telemetry |
| Client | encode/build error | `internal` downstream code; wrapped error to the job |
| Client | transport/read error | `unavailable` downstream code; wrapped error |
| Client | response > 1 MiB | `internal` downstream code; error, body discarded |
| Client | non-2xx | `*usersclient.Error` (`Path`, `Status`, `StatusCode`, `Code`, `Detail`); `Code` is the body's Connect `code` field, else `error` |
| Job | undecodable 2xx body | `users: decode <path> response: …` |
| Runner | any job error | failure metric + log, `RecordJob(error)`, wrapped `runner: <name>: …`; service mode discards, Lambda returns |

There is no retry and no second post anywhere in this chain. A failed execution is retried only by the next cron tick or by EventBridge's own configuration.

## Result counters

`jobs.Result` carries all seven counters; each job fills only its endpoint's fields, the rest stay zero (and are logged as zero):

| Counter | Filled by |
|---------|-----------|
| `Deleted` | `session-cleanup`, `payment-events-cleanup` |
| `Canceled` | `payment-sweep` |
| `Applied`, `Stale`, `Ignored`, `Retried`, `Orphaned` | `payment-events-process` |
