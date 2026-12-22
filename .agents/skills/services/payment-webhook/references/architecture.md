# Architecture: placement, boot, and shutdown

Use this file to decide where new code belongs, what boot must do, and how shutdown behaves. For interfaces, constants, errors, inputs, factories, and adapters, use [conventions](conventions.md). Read the code for the current file inventory.

## Placement rules

- Put HTTP status and response-body decisions only in `internal/handlers/paddle/`. Put no status code in validator, events, or queue code.
- Put the bounded read, signature check, and envelope gate in `internal/platform/validator/`. Put Paddle body parsing in `internal/platform/events/`. Put message shaping and SQS transport in `internal/platform/queue/`.
- Queue code imports no HTTP type. The queue contract in `internal/platform/queue/types.go` carries no SDK type across the seam.
- Put probe handlers in `internal/handlers/probes/`. Probe handlers return constants and read no dependency.

## Dependency direction

- `internal/router/` depends on `internal/handlers/paddle/`, `internal/handlers/probes/`, `internal/platform/validator/`, `internal/platform/queue/`, and `internal/platform/observability/`.
- `internal/handlers/paddle/` depends inward on validator, events, queue, and the observability seam. The handler imports no AWS SDK type.
- `internal/platform/validator/` depends inward on `internal/platform/events/` for the addressability parse. Validator code imports no Gin type.
- Only `internal/platform/observability/adapters/` and `internal/platform/observability/otel/` import OpenTelemetry SDK types. The `Telemetry` interface imports no OTel type.

## Boot sequence

`internal/app/boot/boot.go` performs these steps in this order:

1. Read the deployment flick from the process environment.
2. Resolve `Config` once from the selected plane.
3. Build the SQS publisher from the resolved queue URL and publish budget.
4. Boot observability from the resolved OTel fields and the flick.
5. Defer observability shutdown.
6. Build the router from the frozen config, the publisher, and the telemetry seam.
7. Serve until SIGINT or SIGTERM, then drain.

A publisher failure stops the boot before observability starts. A config failure stops the boot before any client exists.

Do not move step 2 into a request handler. Do not re-read a plane per request. Do not build a second publisher per request.

## Router and middleware

- `internal/router/router.go` clamps the read bound to `min(MAX_BODY_BYTES, queue.SQSMessageCeiling)` at wiring. No handler re-derives the bound.
- The router mounts only `GET /api/v1/health`, `GET /api/v1/ready`, and `POST /api/v1/webhook/paddle`. Add no second ingress under this router.
- `gin.Default()` installs the logger and recovery middleware first. `observability.Wire` then installs otelgin on a wired boot only. The null boot installs nothing.
- `boot.NewHTTPServer` sets only `Addr` and `Handler`. The server configures no read, write, or idle timeout. The body bound, the publish budget, and the drain budget are the only time bounds.

## Shutdown

- `internal/app/server/` catches SIGINT and SIGTERM, shields `http.ErrServerClosed`, and drains in-flight requests within `DRAIN_TIMEOUT`.
- An incomplete drain returns an error. The process exits on that error.
- Boot then drains observability under a separate 15-second budget. A telemetry drain failure logs and does not change the exit path.

## Precedence on conflict

Code wins. `docs/` explains current behaviour. `specification/` records past decisions. Report a code-versus-docs conflict; do not rewrite code to match a stale doc.

[Back to the briefing](../SKILL.md)
