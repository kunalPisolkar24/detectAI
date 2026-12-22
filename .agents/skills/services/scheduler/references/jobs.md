# Jobs: contract, registry, runner, gating, and per-job bounds

Use this file for job changes. One execution is one users RPC behind the runner. The job owns the request shape and counter mapping; the client owns the wire.

## Contract

- `contracts.Job` (`internal/jobs/contracts/interfaces.go`) is `Name() string` plus `Run(ctx, Poster, Parameters) (Result, error)`. A job is a stateless value.
- `contracts.Poster` is the only outbound seam a job sees: `Post(ctx, path, body) ([]byte, error)`. `usersclient.Client` satisfies it. Job code never names the concrete client.
- `contracts.Parameters` carries the resolved request values: sweep environment, the four batch/cleanup limits, the retention duration, the batch limit, and the batch lease. A job reads no config and no environment.
- `contracts.Result` carries `Deleted`, `Canceled`, `Applied`, `Stale`, `Ignored`, `Retried`, and `Orphaned`. Each job fills only the fields its endpoint reports; the rest stay zero.
- Job names live in `internal/jobs/contracts/constants.go` and are re-exported by `internal/jobs/constants.go`. Callers use the `jobs.*Name` spellings.

## Registry and runner

- `jobs.NewRegistry()` registers the fixed set once, keyed by `Name()`: `session-cleanup`, `payment-sweep`, `payment-events-cleanup`, `payment-events-process`. `Names()` returns them sorted. No job registers dynamically.
- `runner.Runner.Run` is the single execution seam for cron and Lambda. It looks the job up, applies the per-job timeout, opens the job span, runs the job once, logs the outcome, and records it. See [observability](observability.md).
- Timeout selection is per job: `payment-events-process` uses `PAYMENT_BATCH_TIMEOUT`; every other job uses `JOB_TIMEOUT`.
- An unknown name returns `runner: unknown job "<name>"` before any span or call. A job error returns wrapped as `runner: <name>: <err>`. A decode failure inside a job wraps as `users: decode <path> response: <err>`.
- The runner records on every run: job counter and duration always, the failure counter only on error. It never retries. One `Run` call is one job execution is one users POST.

## Wire: what the users client owns

- `usersclient.Client.Post` marshals the body as JSON and POSTs to `USERS_BASE_URL + path` with `Content-Type: application/json`, `Connect-Protocol-Version: 1`, and `x-api-key: <USERS_API_KEY>`. No other credential rides outbound.
- The client reuses one transport (`MaxIdleConnsPerHost` 4) across invocations. It sets no client timeout of its own; the runner's context bounds the call.
- A response over 1 MiB fails as an internal downstream outcome. A non-2xx response returns `*usersclient.Error` with the status, the Connect `code` from the body (or `error` when absent), and at most 256 bytes of trimmed detail. The API key never appears in an error.
- Transport, read, encode, and build failures return wrapped errors, not `*usersclient.Error`. Classify by the recorded downstream code, not by Go type alone.
- JSON `dtos.go` tags are the Connect wire spelling (`batchLimit`, `environment`, `sweepTime`, `olderThan`, `lease`, and the response counters). Rename a tag only with the users contract change in the same commit.

## `*_SPEC` gating

- Config trims `SESSION_CLEANUP_SPEC`, `PAYMENT_SWEEP_SPEC`, `PAYMENT_EVENTS_CLEANUP_SPEC`, and `PAYMENT_BATCH_SPEC`. Blank means unset. This service ships all four unset; enabling a schedule is an operator choice in the env file.
- `boot.NewScheduler` registers an entry only for a non-empty spec. An empty spec leaves the job in the registry — callable through the runner and Lambda — but cron never fires it.
- A non-empty invalid spec fails the boot, naming the job (`cron spec for <name>: ...`). Registration failure is a boot failure; execution failure is not.
- A cron firing runs the job under a timeout context from `runner.Timeout(name)` and discards the returned error after the runner has logged and recorded it. Cron keeps firing on later ticks.
- Lambda ignores specs entirely. The EventBridge event names the job; a job with no spec still runs there. See [running](running.md).

## Adding a job: decision checklist

1. Name it once in `contracts/constants.go`; re-export from `internal/jobs/constants.go`. The wire name is the registry key, the Lambda event value, and the metric `job` label.
2. Realize it as a stateless struct in `sessions/` or `payments/` (or a new sibling package): path constant in that package's `constants.go`, request/response DTOs in its `dtos.go`, one file for the job. `Run` builds the request from `Parameters`, posts once, unmarshals, and maps only reported counters.
3. Register it exactly once in `jobs.NewRegistry()`. No other call site builds a registry.
4. Add any new request value end to end: a `Parameters` field, a config key with default and `Resolve` rule in [config](config.md), and the mapping in `boot/wiring.go`. Pass no environment read into the job.
5. If cron may fire it, add the `*_SPEC` field in config and one entry in `boot.NewScheduler`. Leave the spec unset in the shipped template.
6. Decide its timeout class. Only the payment batch job uses the batch timeout today; a new long-running job needs its own config decision, not a silent share of `JOB_TIMEOUT`.
7. Add the tests in [testing](testing.md): expected path, body, and `Result` against an `httptest` users stub.

## Per-job bounds

| Job | Users path (code) | Request from `Parameters` | `Result` fields |
|---|---|---|---|
| `session-cleanup` | `POST /users.v1.UserService/Cleanup` | `batchLimit` | `Deleted` |
| `payment-sweep` | `POST /users.v1.PaymentWorkerService/Sweep` | `environment`, `batchLimit`, `sweepTime` (now, UTC, RFC3339Nano) | `Canceled` |
| `payment-events-cleanup` | `POST /users.v1.PaymentWorkerService/Cleanup` | `olderThan` (proto duration), `batchLimit` | `Deleted` |
| `payment-events-process` | `POST /users.v1.PaymentWorkerService/ProcessBatch` | `batchLimit`, `lease` (proto duration) | `Applied`, `Stale`, `Ignored`, `Retried`, `Orphaned` |

- The sweep sends the resolved `PADDLE_ENVIRONMENT` and a fresh sweep time per run. A job never hardcodes an environment, a batch limit, a lease, or a retention.
- Durations render with `payments.protoDuration` in protojson canonical form (`120s`, `1.5s`, `0s` at or below zero). Reuse it; do not format durations ad hoc.
- The README table names `PaymentService.Sweep` and `PaymentService.Cleanup`. Code posts to `PaymentWorkerService`. Code wins.

## Never

- Never let a job loop over batches, retry a POST, or fan out to a second path. Batching, claiming, and processing happen inside the users service.
- Never let a job set a header, read a credential, or import `net/http`. Headers and the key belong to `usersclient`.
- Never fill `Result` fields the endpoint did not report. A zero is a claim the counter did not move.

[Back to the briefing](../SKILL.md)
