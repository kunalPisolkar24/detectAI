# Architecture: placement, dual runtime, boot, and shutdown

Use this file to decide where new code belongs, how the runtime is selected, and how boot and shutdown behave. For the job contract, use [jobs](jobs.md). For interfaces, constants, inputs, and factories, use [conventions](conventions.md). Read the code for the current file inventory.

## Placement rules

- Put runtime selection only in `cmd/scheduler/main.go`. It reads `AWS_LAMBDA_RUNTIME_API` once and starts exactly one mode.
- Put composition only in `internal/app/boot/`: `boot.go` runs service mode, `lambda.go` builds the Lambda handler, `scheduler.go` registers cron entries, `wiring.go` holds the shared `newCore`, observability boot, and the HTTP server constructor, `lifecycle.go` drains registered closers.
- Put signal handling and HTTP drain only in `internal/app/server/`. Put probe routes only in `internal/router/` and probe bodies only in `internal/handlers/probes/`.
- Put job vocabulary in `internal/jobs/contracts/`, job realizations in `internal/jobs/sessions/` and `internal/jobs/payments/`, and the fixed registry in `internal/jobs/registry.go`.
- Put execution (timeout, span, recording) in `internal/platform/runner/`. Put users transport (headers, limits, error type) in `internal/platform/usersclient/`. Put telemetry in `internal/platform/observability/`.
- Put no job trigger on the HTTP surface. The router mounts probes only; scheduled work never enters through it.

## Dependency direction

- `internal/app/boot/` depends on `internal/config/`, `internal/jobs/`, `internal/platform/runner/`, `internal/platform/usersclient/`, `internal/platform/observability/`, `internal/router/`, and `internal/app/server/`.
- `internal/jobs/sessions/` and `internal/jobs/payments/` depend inward on `internal/jobs/contracts/` only. Job code imports no `net/http` type and no usersclient type.
- `internal/platform/runner/` depends on `internal/jobs/` (registry and aliases) and the observability seam. `internal/platform/usersclient/` depends on the observability seam only; it satisfies `contracts.Poster` structurally and imports no jobs package.
- `internal/router/` depends on `internal/handlers/probes/` and the observability seam.
- Only `internal/platform/observability/otel/` and `internal/platform/observability/adapters/` import OpenTelemetry SDK types. The `Telemetry` interface imports no OTel type.
- `internal/config/factories/` assembles planes and AWS clients. Plane and adapter code imports no handler, job, or runner type.

## Runtime selection

- `boot.IsLambdaEnvironment()` reports a non-empty `AWS_LAMBDA_RUNTIME_API`. Empty or unset selects service mode. No trimming, no second signal.
- Service mode runs the Gin probe server plus `robfig/cron/v3`. Lambda mode runs the `aws-lambda-go` handler. Neither mode starts the other mode's machinery.
- One binary and one image serve both modes. The Dockerfile entrypoint is `/app/scheduler` in both. No Lambda Web Adapter sits in front of this service.

## Boot: service mode

`internal/app/boot/boot.go` (`Run`) performs these steps in this order:

1. Read the deployment flick from the process environment.
2. Resolve `Config` once via `config.Load`, which re-reads the flick, selects the plane, and runs `Resolve`.
3. Create a `Lifecycle` and defer its drain.
4. Build the shared core via `newCore`: boot observability, build the users client, map `Config` into `jobs.Parameters`, build the runner over a fresh `jobs.NewRegistry()`.
5. Build the cron scheduler from the runner. A spec failure stops the boot. Defer cron stop.
6. Serve `router.New(obs)` via `server.Run` until SIGINT or SIGTERM, then drain.

Deferred functions run LIFO on exit: cron stops before the lifecycle drain. A config failure stops the boot before any client exists. An observability boot failure stops the boot inside `newCore`.

## Boot: Lambda mode

`internal/app/boot/lambda.go` (`LambdaHandler`) performs these steps:

1. Read the flick and resolve `Config` once, at cold start.
2. Build the shared core once via `newCore` with a nil lifecycle. No cron loop, no HTTP server, no lifecycle drain is registered.
3. Return the per-invocation handler. A flick, config, or core failure returns a `failedHandler` that yields that stored error on every invocation.
4. Per invocation: defer a warn-only telemetry flush, trim the event `job`, reject a blank job, run the named job through the shared runner, and return its error unwrapped by the handler.

## Router and server

- `internal/router/router.go` sets `gin.ReleaseMode`, builds `gin.New()`, installs `observability.Wire` first, then `gin.Logger()` and `gin.Recovery()`. It mounts only `GET /api/v1/health` and `GET /api/v1/ready`.
- `boot.NewHTTPServer` sets only `Addr` and `Handler`. The server configures no read, write, or idle timeout. The drain budget is the only HTTP time bound.
- Probe handlers return constants and read no dependency. A 200 proves only that the process serves HTTP.

## Shutdown and drain

- `internal/app/server/` catches SIGINT and SIGTERM, shields `http.ErrServerClosed`, and drains in-flight requests within `DRAIN_TIMEOUT`. An incomplete drain returns an error and the process exits on it.
- `Lifecycle.Drain` runs closers in registration order, each under its own budget context. A closer failure logs and draining continues; it does not change the exit path. Only the observability drain is registered, at 15 seconds.
- Lambda mode registers no shutdown. Telemetry flushes per invocation instead. See [observability](observability.md).

## Precedence on conflict

Code wins. `README.md` explains intent and drifts on details (for example the sweep and cleanup RPC names). Report a code-versus-README conflict; do not rewrite code to match a stale README.

[Back to the briefing](../SKILL.md)
