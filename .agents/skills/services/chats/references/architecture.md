# Architecture: placement, boot, router wiring, and shutdown

Use this file to decide where new code belongs, what boot must do, and how shutdown behaves. For interfaces, constants, errors, inputs, and factories, use [conventions](conventions.md). Read the code for the current file inventory.

## Placement rules

- Put Connect status and response-shape decisions only in `internal/handlers/`. Put no Connect code in services, repository, or platform code.
- Put the eight RPC implementations and proto mapping in `internal/handlers/chat/`. Put probe handlers in `internal/handlers/probes/`. Put domain-to-Connect mapping in `internal/handlers/apierrors/`.
- Put use cases, validation recording, and cache-aside orchestration only in `internal/services/chat/`. Put Mongo queries only in `internal/repository/chat/`.
- Put the Mongo connection in `internal/platform/db/`, the Redis plane in `internal/platform/cache/`, and OpenTelemetry in `internal/platform/observability/`.
- Put shared document shapes, enums, sentinel errors, limits, and the cursor codec in `internal/models/`. Models code imports no store, transport, or telemetry type.

## Dependency direction

- `internal/router/` depends on `internal/handlers/`, the `services.Service` interface, the `db.Database` interface, the cache limiter interface, and the observability seam.
- `internal/handlers/chat/` depends inward on `services.Service`, `apierrors`, and `auth.OwnerFrom`. The handler imports no repository, cache, database, or OTel type.
- `internal/services/chat/` depends inward on the repository, entries-cache, locker, and coalescer interfaces plus the telemetry seam. It imports no Mongo, Redis, or Connect type.
- `internal/repository/chat/` depends inward on `internal/models/` and the telemetry seam. Only it and `internal/platform/db/` import Mongo driver types.
- Only `internal/platform/cache/client/` constructs the Redis driver. Store, limiter, and lock code consume its `UniversalClient`.
- Only `internal/config/adapters/` and `internal/config/factories/` import AWS SDK types. `Resolve` reads the `planes.Source` interface only.
- Only `internal/platform/observability/otel/` and `internal/platform/observability/adapters/` import OpenTelemetry SDK types. The `Telemetry` interface imports no OTel type.

## Boot sequence

`internal/app/boot/boot.go` performs these steps in this order:

1. Read the deployment flick, then resolve `Config` once through `config.Load`.
2. Create the lifecycle registry and defer its drain.
3. Open a 10s boot budget for the dependency build.
4. Boot observability from the resolved OTel fields and the flick. Register its drain.
5. Connect MongoDB with retry every 500ms inside the boot budget. Register disconnect.
6. Build the repository, which ensures its indexes. An index failure stops the boot.
7. Build the Redis plane under its own 5s budget. Register disconnect.
8. Build the chat service and router, then serve until SIGINT or SIGTERM.

A config failure stops the boot before any client exists. An observability, Mongo, repository, or malformed-Redis-endpoint failure stops the boot before serving. An unreachable Redis does not stop the boot: the diagnostic ping warns, and the lazy client reconnects on later use.

Do not move step 1 into a request handler. Do not re-read a plane per request. Do not build a second client per request.

## Router and interceptors

- `internal/router/router.go` builds `gin.New()` in release mode. `observability.Wire` installs otelgin first on a wired boot only, then `gin.Logger()` and `gin.Recovery()` follow. The null boot installs no otelgin middleware.
- Mounts are `GET /api/v1/health`, `GET /api/v1/ready`, the Connect `grpchealth` handler for `chats.v1.ChatService`, reflection v1 and v1alpha, and the `ChatService` handler. Probes, health, and reflection sit outside the RPC interceptor chain.
- Wire the RPC interceptors in exactly this order: telemetry, timeout, auth, rate limit. See [api](api.md) for the contract each one carries.
- The 8s RPC timeout is the `rpcTimeout` constant in `internal/router/constants.go`, passed to the timeout interceptor at wiring. No handler re-derives it.
- `boot.NewHTTPServer` sets `Addr`, `Handler`, and protocols: HTTP/1.1 plus unencrypted HTTP/2 on the same port. It sets no read, write, or idle timeout. The RPC timeout, the 5s Mongo server-selection timeout, and the drain budget are the time bounds.

## Shutdown

- `internal/app/server/` catches SIGINT and SIGTERM, shields `http.ErrServerClosed`, and drains in-flight requests within `DRAIN_TIMEOUT`. An incomplete drain returns an error and the process exits on it.
- The deferred lifecycle drain then runs in registration order: observability under 15s, Mongo disconnect under 5s, Redis disconnect under 5s. See [observability](observability.md) for the per-adapter caps inside the telemetry drain.
- A lifecycle close error logs and changes nothing. The HTTP drain verdict alone decides the exit path.

## Precedence on conflict

Code wins. `docs/` explains current behaviour. `specification/` records past decisions. Report a code-versus-docs conflict; do not rewrite code to match a stale doc.

[Back to the briefing](../SKILL.md)
