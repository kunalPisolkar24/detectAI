# Architecture

One SQS message in, one users call out — or a deliberate drop, or a failure left queued. Start with [Quick Start](../getting-started/quickstart.md) if nothing is running. Message handling: [Consumers and Mapping](consumers-and-mapping.md).

## What this service is

Stateless queue consumer. No database, no cache, no dedup store, no business rules: each consumer maps one message to one downstream call and discards the verdict, so a duplicate still acks. Redelivery is the retry mechanism; sequential order is the FIFO mechanism.

## Module map

```text
internal/
├── app/boot/          composition root for both modes: config → observability → usersclient → consumers → registry; Lambda handler; lifecycle drain
├── app/server/        serve until SIGINT/SIGTERM, drain in-flight requests
├── router/            gin engine (probes only), otelgin wired when telemetry is live
├── handlers/probes/   GET /health, GET /ready — answer 200, check nothing
├── consumers/
│   ├── contracts/     Consumer interface + normalized Message (no transport types cross)
│   ├── payments/      the one consumer: attribute mapping, drop rules
│   └── registry.go    queue ARN → consumer (Lambda routing)
├── platform/
│   ├── queue/         dev-plane transport: Poller + SQSQueue (receive/delete)
│   ├── processor/     sequential batch runner, per-message timeout, failed ids out
│   ├── usersclient/   the one outbound seam: Connect JSON, x-api-key, error typing
│   └── observability/ Telemetry seam; otel/ = wired build, adapters/ = signal providers
└── config/            typed Config + Resolve · dev/prod planes · fail-fast (adapters/, factories/, planes/)
```

Dependencies point inward: consumers face `contracts.Message` and the users client only — never SQS types. The poller and the Lambda handler both feed the same `processor.Process`.

## The seams

```mermaid
classDiagram
    class Consumer {
        <<interface>>
        +Name()
        +Handle(ctx, msg)
    }
    class Payments {
        -client
        -environment: string
        +Handle(ctx, msg)
    }
    class Registry {
        -byARN: map
        +Lookup(arn)
    }
    class Queue {
        <<interface>>
        +Receive(ctx, batchSize, wait)
        +DeleteBatch(ctx, msgs)
    }
    class SQSQueue {
        -client
        -url: string
    }
    class SQSClient {
        <<interface>>
        +ReceiveMessage(ctx, params)
        +DeleteMessageBatch(ctx, params)
    }
    class Telemetry {
        <<interface>>
        +TrackJob(ctx, job)
        +RecordJob(job, status, duration)
        +RecordFailure(job, reason)
        +RecordDownstream(procedure, code, duration)
        +Flush(ctx)
        +Shutdown(ctx)
    }
    Consumer <|.. Payments
    Registry o--> Consumer : route per queue ARN
    Queue <|.. SQSQueue
    SQSQueue o--> SQSClient
    note for Consumer "one method does the work - transports normalize into contracts.Message before this seam"
    note for Registry "blank ARNs and nil consumers never register - an unset PAYMENTS_QUEUE_ARN means no route"
    note for Queue "the dev-plane surface only - Lambda never polls, the event source mapping owns delivery"
    note for Telemetry "no OTel import crosses this seam - instruments and vocabulary live in observability"
```

## Boot wiring — both modes share one core

`internal/app/boot.newCore` is the single composition point: observability (`BootObservability`, zap JSON logger + OTel gate) → `usersclient.New` → `payments.NewPayments(client, cfg.PaddleEnvironment, logger)` → `consumers.NewRegistry({cfg.PaymentsQueueARN: payments})`. The two entrypoints differ only in what they do with the core:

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
        +IsLambdaEnvironment()
    }
    class config {
        <<package>>
        +Load()
        +DeploymentFlick()
    }
    class core {
        <<package>>
        +Registry
        +Payments
        +Obs
    }
    class poller {
        <<package>>
        +Run(ctx)
    }
    class server {
        <<package>>
        +Run(server, drain)
    }
    main --> boot : AWS_LAMBDA_RUNTIME_API set?
    boot --> config : Load names the Config
    boot --> core : newCore, once
    boot --> poller : service mode only
    boot --> server : service mode only
    note for main "set - lambda.Start(LambdaHandler()) - unset - boot.Run() or log.Fatal"
    note for boot "Lambda passes a nil lifecycle - no shutdown drain, telemetry flushes per invocation instead"
    note for poller "one goroutine per configured queue - today exactly one, bound to PaymentsQueueURL"
    note for core "service mode creates a 10s boot context for newCore (the composition itself is in-process and does not consume it) - the poller context is cancelled when the HTTP server returns"
```

## Service mode

`boot.Run`: flick → `config.Load` → `newCore` → start pollers → `server.Run` serves the probe surface until SIGINT/SIGTERM, then drains HTTP within `DRAIN_TIMEOUT`. Deferred on return, in LIFO order: pollers cancelled, boot context cancelled, lifecycle drained (observability shutdown under a 15 s budget). A receive failure never exits the process — the poller logs, backs off 2 s, and retries; even an unreachable queue leaves the probes answering 200.

```mermaid
graph LR
    START(["start: cmd/workers, no AWS_LAMBDA_RUNTIME_API"]) --> FLICK["resolve the plane flick"]
    FLICK --> LOAD["config.Load — the typed Config"]
    LOAD -->|"config error"| DIE["log.Fatal: named ConfigError"]
    LOAD --> CORE["newCore: observability,<br/>usersclient, payments, registry"]
    CORE --> POLL["start pollers<br/>(one goroutine per queue)"]
    POLL --> SERVE["probes serve :PORT"]
    SERVE --> SIG["SIGINT/SIGTERM"]
    SIG --> DRAIN["drain HTTP within<br/>DRAIN_TIMEOUT (5s default)"]
    DRAIN --> STOP["cancel pollers,<br/>drain observability (15s budget)"]
    STOP --> END(["end: process exits"])
    DIE --> END
```

## Lambda mode

`boot.LambdaHandler` runs at cold start: flick → `config.Load` → `newCore` with a nil lifecycle. Any boot failure becomes a `failedHandler` that returns that error on every invocation. The returned handler, per invocation: empty batch → no-op; otherwise route on `Records[0].EventSourceARN` (unknown ARN → every record returned as a partial batch failure, logged, nil error); normalize records to `contracts.Message`; `processor.Process` under `TrackJob`; return failed ids as `SQSEventResponse.BatchItemFailures`. Telemetry flushes after every invocation (deferred) because the container stays warm and no shutdown follows. The event source mapping owns polling, deletion of successes, and redelivery of returned failures.

```mermaid
graph LR
    START(["start: cold start, AWS_LAMBDA_RUNTIME_API set"]) --> LOAD["config.Load + newCore, once"]
    LOAD -->|"boot error"| FAILH["failedHandler —<br/>every invocation returns the error"]
    LOAD -->|"ok"| WAIT["lambda.Start waits<br/>for SQS events"]
    WAIT --> INV{"records?"}
    INV -->|"none"| NOOP["empty response"]
    INV -->|"some"| ROUTE{"Records[0] ARN<br/>registered?"}
    ROUTE -->|"no"| ALLFAIL["all records as<br/>partial batch failures"]
    ROUTE -->|"yes"| PROC["processor.Process<br/>sequential, per-message timeout"]
    PROC --> RESP["failed ids as<br/>BatchItemFailures"]
    NOOP --> FLUSH["Obs.Flush (deferred,<br/>warn on error)"]
    ALLFAIL --> FLUSH
    RESP --> FLUSH
    FLUSH --> END(["end: invocation returns"])
    FAILH --> END
```

## Runtime model

Sequential per batch, in delivery order — a failure never stops the batch, preserving per-group FIFO order. Per-message context timeout is `INGEST_TIMEOUT` (30 s default). No worker pool, no app-side retry loop, no parallelism: concurrency is goroutines across queues (service mode) or Lambda instances, never within a batch.

- **Probes check nothing.** `/health` and `/ready` always answer 200 once the process serves HTTP. Boot validation (config, credentials, URLs) already passed or the process never started.
- **Config freezes at boot.** Service mode re-reads nothing; Lambda re-reads per cold start.

## Probes

| Path | Answer |
|------|--------|
| `GET /api/v1/health` | 200 `{"status":"ok"}` |
| `GET /api/v1/ready` | 200 `{"status":"ready"}` |

Open endpoints (no auth), service mode only. The compose healthcheck runs `cmd/healthcheck`, which GETs `/api/v1/ready` on `127.0.0.1:$PORT` (3 s timeout, default port 8096).
