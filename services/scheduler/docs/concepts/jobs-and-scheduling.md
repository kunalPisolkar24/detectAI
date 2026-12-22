# Jobs and Scheduling

One registry, one runner, one outbound client — shared by both runtimes. A job builds one request, posts once, maps the counters its endpoint reports. Per-job wire detail: [Jobs and Users Contract](../reference/jobs-and-users-contract.md).

## Registry

`jobs.NewRegistry()` registers the fixed four at boot, keyed by `Job.Name()`:

| Name | Spec key (service mode) | Timeout |
|------|-------------------------|---------|
| `session-cleanup` | `SESSION_CLEANUP_SPEC` | `JOB_TIMEOUT` (30 s) |
| `payment-sweep` | `PAYMENT_SWEEP_SPEC` | `JOB_TIMEOUT` (30 s) |
| `payment-events-cleanup` | `PAYMENT_EVENTS_CLEANUP_SPEC` | `JOB_TIMEOUT` (30 s) |
| `payment-events-process` | `PAYMENT_BATCH_SPEC` | `PAYMENT_BATCH_TIMEOUT` (90 s) |

`Runner.Timeout(name)` is the only place the batch split lives: `payment-events-process` gets the batch budget, everything else the job budget.

## Dispatch

```mermaid
graph TB
    START(["start: cron tick or Lambda event"]) --> KNOWN{"job registered?"}
    KNOWN -->|"no"| UNK["runner: unknown job error<br/>(no span, no metric)"]
    KNOWN -->|"yes"| BUDGET["runner applies Timeout(name)<br/>and opens the job span"]
    BUDGET --> RUN["job builds one request,<br/>posts once through Poster"]
    RUN --> ANS{"users answers?"}
    ANS -->|"2xx"| OK["log job completed + counters,<br/>record job success"]
    ANS -->|"transport, non-2xx,<br/>oversized, or decode error"| ERR["log job failed,<br/>record failure (api_call)"]
    OK -->|"service mode"| CEND(["end: result discarded by the cron closure"])
    OK -->|"Lambda mode"| LEND(["end: nil returned"])
    ERR -->|"service mode"| CEND2(["end: error discarded;<br/>next tick is a fresh attempt"])
    ERR -->|"Lambda mode"| LEND2(["end: error returned to EventBridge"])
    UNK --> ENDU(["end: service logs nothing more;<br/>Lambda returns the error"])
```

## One run, end to end

```mermaid
sequenceDiagram
    autonumber
    participant CK as cron (service) or EventBridge (Lambda)
    participant R as runner
    participant T as telemetry
    participant J as job
    participant C as usersclient
    participant U as users service

    CK->>R: Run(ctx, name)
    R->>R: Lookup(name)
    alt unknown job
        R-->>CK: runner: unknown job "…"
    else known job
        R->>T: TrackJob(ctx, name) — span "job"
        T-->>R: ctx + span closer
        R->>R: ctx with Timeout(name)
        R->>J: Run(ctx, Poster, Parameters)
        J->>C: Post(ctx, path, body)
        C->>U: POST baseURL+path<br/>x-api-key · Connect-Protocol-Version: 1
        U-->>C: 2xx counters, or an error
        C-->>J: response bytes, or a typed error
        J-->>R: Result counters, or the error
        R->>T: RecordJob(name, success|error, elapsed)
        opt on error
            R->>T: RecordFailure(name, api_call)
        end
        R-->>CK: result, or runner-wrapped error
    end
    note over R,T: the span closer is deferred - the span ends after RecordJob
    note over C: RecordDownstream is deferred inside Post - one call per attempt
```

## Cron trigger (service mode)

`boot.NewScheduler` registers a job **only when its `*_SPEC` is set**. An unset spec leaves the job registered and callable but never fired; an invalid set spec fails the boot (`cron spec for <name>: …`). Templates ship all four specs unset — schedules are a deployment choice, deliberately not baked in.

Spec grammar is robfig/cron's default parser: 5-field cron (`0 * * * *`) or descriptors (`@every 1m`, `@midnight`). Each tick runs in a fresh background context bounded by `run.Timeout(name)`; the runner applies the same budget again inside `Run`. The closure discards both results (`_, _ = run.Run(...)`) — the runner has already logged and recorded the outcome.

## Lambda trigger

EventBridge Scheduler targets the function with constant JSON input, one rule per job:

```json
{"job":"payment-events-process"}
```

The handler trims the name; a blank name returns `lambda: missing job in event` without touching the runner. The runner's error is returned as the invocation error, so retries and dead-letter handling belong to the EventBridge/Lambda configuration outside this service. `*_SPEC` keys are irrelevant in this mode.

## Failure rules

| Failure | Behaviour |
|---------|-----------|
| Unknown job name | `runner: unknown job %q` before any span/metric; Lambda returns it, cron never produces it (names come from the registry) |
| Job/users error | `RecordFailure(name, api_call)`, `job failed` error log, `RecordJob(name, error, …)`, error wrapped `runner: <name>: …` |
| Success | `job completed` info log with all seven counters (zeros included), `RecordJob(name, success, …)` |
| Retry | **none in this service** — no retry loop, no backoff. Service mode: the next cron tick is a fresh attempt. Lambda mode: EventBridge owns retries/DLQ |
| Timeout | the runner's per-job context deadline; a crossed deadline surfaces as a job error like any other |

One execution is one users RPC: `usersclient` never retries, and a job never posts twice. Idempotency across attempts (e.g. the batch `lease`) is the users service contract — see [Jobs and Users Contract](../reference/jobs-and-users-contract.md).

## The seams

```mermaid
classDiagram
    class Job {
        <<interface>>
        +Name() string
        +Run(ctx, client Poster, params Parameters) Result
    }
    class Poster {
        <<interface>>
        +Post(ctx, path, body) bytes
    }
    class Registry {
        -jobs: map
        +Lookup(name) Job
        +Names() []string
    }
    class Runner {
        -client: Poster
        -registry: Registry
        -params: Parameters
        -obs: Telemetry
        +Run(ctx, name) Result
        +Timeout(name) Duration
        +Names() []string
    }
    class Client {
        -baseURL: string
        -apiKey: string
        -http: http.Client
        -telemetry: Telemetry
        +Post(ctx, path, body) bytes
    }
    class SessionCleanup
    class PaymentSweep
    class PaymentEventsCleanup
    class PaymentBatch
    Job <|.. SessionCleanup
    Job <|.. PaymentBatch
    Job <|.. PaymentEventsCleanup
    Job <|.. PaymentSweep
    Poster <|.. Client
    Runner o--> Registry
    Runner o--> Poster
    Registry o--> Job
    note for Job "one HTTP call against users - builds the request, decodes the counters, nothing else"
    note for Poster "the outbound seam - usersclient.Client is the only real realization; jobs never see headers or HTTP"
    note for Registry "the fixed four, registered once - Names returns them sorted"
    note for Runner "the single execution seam both entrypoints share - timeout, span, log, metrics on every exit"
    note for Client "carries x-api-key, caps the response at 1 MiB, records downstream per attempt"
```
