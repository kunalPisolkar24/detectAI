# Architecture

Four maintenance jobs, one runner, one outbound client. A cron tick (service mode) or an EventBridge event (Lambda mode) names a job; one Connect JSON call to the users service exits, or a runner-wrapped error. No database, cache, or queue client anywhere — `go.mod` has no such dependency.

Run it first: [Quick Start](../getting-started/quickstart.md). Job behaviour: [Jobs and Scheduling](jobs-and-scheduling.md).

## Module map

```text
cmd/
├── scheduler/main.go      mode pick: AWS_LAMBDA_RUNTIME_API set → Lambda handler, else boot.Run
└── healthcheck/main.go    GET http://127.0.0.1:$PORT/api/v1/ready (3 s budget, compose probes)
internal/
├── app/boot/              flick → Load → newCore (observability, client, runner) → cron → HTTP; LambdaHandler; Lifecycle drain registry
├── app/server/            serve until SIGINT/SIGTERM, then Shutdown within DRAIN_TIMEOUT
├── router/                gin engine (Release mode): otelgin when wired, Logger, Recovery; /api/v1 probes only
├── handlers/probes/       GET /health {"status":"ok"}, GET /ready {"status":"ready"} — static, check nothing
├── jobs/                  contracts/ (Job, Poster, Result, Parameters, names); registry; sessions/, payments/
├── platform/runner/       lookup → timeout → span → job → log/metric on every exit
├── platform/usersclient/  one POST seam: headers, 1 MiB cap, typed Error, downstream metric
├── platform/observability/  Telemetry seam + vocabularies; otel/ wired build, adapters/ one provider per signal
└── config/                typed Config + Resolve; planes/ (dev/prod Source), adapters/ (dotenv, Secrets Manager, SSM), factories/
infra/                     compose/compose.yml, environments/.env.example
tests/unit/                black-box unit suites
```

Dependencies point inward: jobs face the `Poster` interface only (no HTTP, headers, or retry in a job package); the runner faces `Poster` + `Telemetry`; `usersclient.Client` satisfies `Poster`. The router has no job trigger — scheduled work never enters through HTTP.

## The two modes

One process runs one mode, picked once in `main`:

```mermaid
graph TB
    START(["start: scheduler binary"]) --> MODE{"AWS_LAMBDA_RUNTIME_API<br/>non-empty?"}
    MODE -->|"no: service mode"| SVC["boot.Run:<br/>config → core → cron → HTTP probes"]
    MODE -->|"yes: Lambda mode"| LAM["LambdaHandler:<br/>config + core once at cold start"]
    SVC --> SERVE["server.Run until SIGINT/SIGTERM"]
    SERVE -->|"signal"| DRAIN["drain: HTTP shutdown<br/>→ cron stop → telemetry shutdown"]
    LAM --> INV["per invocation:<br/>trim job name → runner → flush telemetry"]
    DRAIN --> END(["end: process exits"])
    INV --> END2(["end: result returned to Lambda<br/>(process stays warm)"])
```

| | Service mode | Lambda mode |
|---|---|---|
| Entry | `boot.Run` | `boot.LambdaHandler` (built before `lambda.Start`) |
| Trigger | robfig/cron, jobs with a set `*_SPEC` only | EventBridge event `{"job":"<name>"}` |
| HTTP | probe server on `PORT` | none |
| Job timeout ctx | background ctx per tick, wrapped again by the runner | invocation ctx, wrapped by the runner |
| Failure exit | runner logs/records; closure discards the error | handler returns the error (retry/DLQ are EventBridge-side) |
| Telemetry out | `Lifecycle` drain: observability shutdown, 15 s budget | deferred `Flush` per invocation, warn-only on failure |
| Boot failure | process exits with the error | a handler that returns the same error on every invocation |

Both modes share `newCore`: observability boot, `usersclient.New`, `jobs.NewRegistry()`, frozen `jobs.Parameters` from config, `runner.New`. There is no datastore or queue in the composition.

## Wiring

```mermaid
classDiagram
    class main {
        <<package>>
        +main()
    }
    class boot {
        <<package>>
        +Run()
        +LambdaHandler()
        +newCore(cfg, flick, lifecycle)
        +NewScheduler(cfg, runner)
        +NewHTTPServer(cfg, handler)
    }
    class config {
        <<package>>
        +Load()
        +DeploymentFlick()
    }
    class runner {
        <<package>>
        +New(deps)
        +Run(ctx, name)
        +Timeout(name)
    }
    class jobs {
        <<package>>
        +NewRegistry()
    }
    class usersclient {
        <<package>>
        +New(deps)
        +Post(ctx, path, body)
    }
    class observability {
        <<package>>
        +Boot(cfg, flick)
        +Wire(engine)
    }
    class router {
        <<package>>
        +New(obs)
    }
    class server {
        <<package>>
        +Run(server, drain)
    }
    main --> boot : Run or LambdaHandler
    boot --> config : Load names the Config
    boot --> observability : Boot, null or wired
    boot --> usersclient : New with base URL + API key
    boot --> jobs : NewRegistry, the fixed four
    boot --> runner : New with client, registry, params, timeouts
    boot --> router : New with the telemetry seam
    observability ..> router : Wire joins otelgin on the engine (wired boot only)
    boot --> server : Run until a signal (service mode)
    note for boot "newCore is the single composition point for both entrypoints"
    note for router "probes only - no job is reachable over HTTP"
```

## Boot and shutdown, service mode

1. `DeploymentFlick` → `config.Load` (flick re-read inside `Load`; config freezes).
2. `Lifecycle` created; observability shutdown registered on it during `newCore` (15 s `telemetryBudget`).
3. `newCore`: `BootObservability` (JSON slog to stdout, then `otel.Boot` gate), users client, registry, runner.
4. `NewScheduler`: one cron entry per set `*_SPEC`; an invalid spec fails the boot before anything serves. Scheduler starts immediately.
5. HTTP server on `:<PORT>` with `router.New(obs)`; `server.Run` blocks until SIGINT/SIGTERM or a listen failure.
6. Shutdown is LIFO-deferred: cron stops first, then `Lifecycle.Drain` runs the observability shutdown. HTTP shutdown uses `DRAIN_TIMEOUT`.

Lambda mode skips steps 4–5: no cron loop, no HTTP server, no lifecycle (shutdown is never registered; telemetry flushes per invocation instead).

## Provisioning boundary

This service provisions nothing. The Lambda function, its execution role, and the EventBridge rules are deployment-side (no Lambda/EventBridge Terraform for scheduler exists under `iac/`); the runtime role must allow the prod-plane reads (Secrets Manager + SSM) and log export, and the function needs network reachability to the users service. The config planes themselves are seeded by Orbit — see [Secrets](../guides/secrets.md). Dashboards and alerts for the five instruments live in `iac/observability` — see [Observability](observability.md).
