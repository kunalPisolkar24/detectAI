# Architecture: placement, dual runtime, boot, and shutdown

Use this file to decide where new code belongs, what boot must do in either runtime, and how shutdown behaves. For interfaces, constants, errors, inputs, and factories, use [conventions](conventions.md). For the consumer contract and drop-vs-retry rules, use [consumers](consumers.md). Read the code for the current file inventory.

## Placement rules

- Put each queue consumer in `internal/consumers/<name>/`, the shared vocabulary in `internal/consumers/contracts/`, and ARN routing in `internal/consumers/registry.go`. A consumer imports no transport type.
- Put SQS receive/delete and the long-poll loop in `internal/platform/queue/`. Put the transport-agnostic batch loop in `internal/platform/processor/`. Put downstream HTTP calls in `internal/platform/<downstream>client/`.
- Put boot composition for both runtimes in `internal/app/boot/`. Put process lifecycle in `internal/app/server/`. Put no consumer, queue, or downstream construction anywhere else.
- Put probe handlers in `internal/handlers/probes/`. Probe handlers return constants and read no dependency. Put no scheduled work behind the router.

## Dependency direction

- `internal/platform/processor/` depends only on `internal/consumers/contracts/`.
- `internal/platform/queue/` depends on `contracts.Consumer` and the observability seam. Only `sqs.go` and `interfaces.go` in that package name AWS SDK types; the `Queue` interface and `queue.Message` carry none across the poller seam.
- `internal/consumers/payments/` depends inward on `contracts` and the concrete `*usersclient.Client`. The payments consumer is the one caller coupled to a concrete downstream client.
- `internal/platform/usersclient/` depends only on the observability seam. It imports no Gin type, no AWS type, and no other service's package.
- Only `internal/platform/observability/otel/` and `internal/platform/observability/adapters/` import OpenTelemetry SDK types. The `Telemetry` interface imports no OTel type.
- `internal/config/factories/` builds the plane sources; `internal/config/planes/` merges them; `internal/config/adapters/` reads each plane once at construction.

## Runtime selection

- `cmd/workers/main.go` checks `AWS_LAMBDA_RUNTIME_API` only. Non-empty selects `lambda.Start(boot.LambdaHandler())`; empty runs `boot.Run()`. No config key overrides this choice.
- Service mode boots the probe server plus one long-poll goroutine per wired queue. Lambda mode boots neither: the SQS event source mapping owns polling, deletion, and redelivery.

## Service-mode boot sequence

`internal/app/boot/boot.go` performs these steps in this order:

1. Read the deployment flick from the process environment.
2. Resolve `Config` once from the selected plane.
3. Build the shared core under a 10-second boot budget: observability first, then the users client, the payments consumer, and the registry keyed by `PAYMENTS_QUEUE_ARN`.
4. Load the AWS default config and build the SQS client, applying `AWS_ENDPOINT_URL_SQS` as an explicit base endpoint when set.
5. Start one `queue.Poller` goroutine on a cancellable context.
6. Serve the probe server until SIGINT or SIGTERM, then drain.

A config failure stops the boot before any client exists. An observability failure stops `newCore` before the users client, the registry, the pollers, and the server exist. An AWS config failure in step 4 stops the boot before the server binds.

## Lambda boot sequence

- `LambdaHandler()` performs steps 1–3 once at cold start, with no lifecycle registry. Any failure becomes a `failedHandler` that returns that error on every invocation.
- Each invocation defers a telemetry `Flush`, then `handleBatch` routes the whole batch on the first record's `EventSourceARN`.

## Router

- `internal/router/router.go` builds `gin.New()` in release mode, installs observability wiring first, then the gin logger and recovery middleware.
- The router mounts only `GET /api/v1/health` and `GET /api/v1/ready`. Add no ingress for queue work.
- `boot.NewHTTPServer` sets only `Addr` and `Handler`. The server configures no read, write, or idle timeout. `DRAIN_TIMEOUT` and `INGEST_TIMEOUT` are the time bounds that exist.

## Shutdown

- `internal/app/server/` catches SIGINT and SIGTERM, shields `http.ErrServerClosed`, and drains in-flight HTTP requests within `DRAIN_TIMEOUT`. An incomplete drain returns an error.
- When `server.Run` returns, the poller context is cancelled and the poller loop stops. A receive or backoff sleep in progress exits on that cancellation.
- Boot then drains the lifecycle closers in registration order, each under its own budget. The observability drain carries a 15-second budget. A drain failure logs and does not change the exit path.
- Lambda mode has no shutdown. Telemetry flushes after every invocation instead; see [observability](observability.md).

## Precedence on conflict

Code wins. `README.md` explains current behaviour at summary depth. Report a code-versus-README conflict; do not rewrite code to match a stale README.

[Back to the briefing](../SKILL.md)
