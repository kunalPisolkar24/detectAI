# Architecture: placement, boot, router wiring, and shutdown

Use this file to decide where new code belongs, what boot must do, and how shutdown behaves. For interfaces, constants, errors, inputs, and factories, use [conventions](conventions.md). Read the code for the current file inventory.

## Placement rules

- Put Connect status and response-shape decisions only in `internal/handlers/`. Put no Connect code in services, repository, or platform code.
- Put each RPC implementation and proto mapping in its face package: `internal/handlers/auth/` (auth and user), `payments/` (payment and worker), `chats/`, `inference/`. Put probe handlers in `internal/handlers/probes/`. Put domain-to-Connect mapping in `internal/handlers/apierrors/`.
- Put use cases only in `internal/services/`: `auth/`, `payments/`, `usage/`, plus the `chats/` and `inference/` facades. Put cache-aside wrappers in `internal/services/auth/cache/` and `internal/services/payments/cache/`; each implements the repository interface it wraps.
- Put Postgres access only in `internal/repository/{auth,payments,usage}/` over generated sqlc. Put query text in `database/queries/`, tables and SQL functions in `database/migrations/`, and generated Go in `internal/platform/db/sqlc/`.
- Put the pgx pool in `internal/platform/db/`, the Redis plane in `internal/platform/cache/`, downstream clients in `internal/platform/client/`, identity verifiers in `internal/platform/auth/`, and OpenTelemetry in `internal/platform/observability/`.
- Put shared document shapes, enums, and sentinel errors in `internal/models/`. Models code imports no store, transport, or telemetry type.

## Dependency direction

- `internal/router/` depends on `internal/handlers/`, the `db.Database` interface, the auth `SessionLookup`, the rate limiter, and the observability seam. `internal/app/boot/` is the only place `Config` fields become collaborators.
- `internal/handlers/*/` depends inward on the `internal/services` interfaces, `apierrors`, and the auth interceptor helpers (`UserIDFrom`, `SessionID`). A handler imports no repository, cache, pool, or OTel SDK type.
- `internal/services/auth/` depends inward on repository interfaces, `password.Hasher`, and `geo.Locator`. `internal/services/payments/` depends inward on `repository.Transactor`, the payments repository interfaces, the Paddle client, and cache invalidators; it reads a Connect code only to classify a Paddle fault.
- `internal/repository/` depends inward on `internal/models/` and generated sqlc. Only it, `internal/platform/db/`, and the pgx tracer in observability touch pgx types.
- Only `internal/platform/cache/client/` constructs the Redis driver. Store, limiter, and lock realizations consume its client.
- Only `internal/config/adapters/` and `internal/config/factories/` import AWS SDK types. `Resolve` reads the `planes.Source` interface only.
- Only `internal/platform/observability/otel/` and `internal/platform/observability/adapters/` import OpenTelemetry SDK types. The `Telemetry` interface methods carry no OTel type.

## Boot sequence

`internal/app/boot/boot.go` performs these steps in this order:

1. Resolve `Config` once through `config.Load`: flick, plane source, then `Resolve`. See [config](config.md).
2. Create the lifecycle registry and defer its drain.
3. Boot observability from the resolved OTel fields. Register its shutdown. A blank endpoint installs `NullTelemetry`.
4. Open a 10s boot budget. Connect Postgres with retry every 500ms inside it (5s dial timeout per attempt). Register pool disconnect.
5. Build the Redis plane under its own 5s budget. A malformed endpoint stops the boot; an unreachable Redis warns and boots on Postgres alone. Register disconnect.
6. Build the OAuth verifier, the geo locator (real only when enabled, otherwise `Null`), and the chats, inference, and Paddle clients (each `Null` when its URL/key pair is unset). Any construction failure stops the boot.
7. Build services and the router: cache wrappers, auth/user/OAuth, payments, usage, facades, interceptors. See the router rules below.
8. Serve until SIGINT or SIGTERM, then drain. The deferred lifecycle drain runs last.

A config, observability, Postgres, malformed-Redis, verifier, or client-construction failure stops the boot before serving. Do not move step 1 into a request handler. Do not re-read a plane per request. Do not build a second client per request.

## Router and interceptors

- `internal/router/router.go` builds `gin.New()` in release mode, installs `gin.Logger()` and `gin.Recovery()` first, then `observability.Wire` installs otelgin on a wired boot only. The null boot installs nothing.
- Mounts are `GET /api/v1/health`, `GET /api/v1/ready`, and the six Connect handlers (`AuthService`, `UserService`, `PaymentService`, `PaymentWorkerService`, facade `ChatService`, facade `InferenceService`), each on its proto path with the same interceptor set. There is no grpchealth mount, no reflection mount, and no timeout interceptor.
- Wire the interceptors in exactly this order, unary then its streaming counterpart: telemetry, API key, client info, user auth, session activity (unary only), rate limit. See [api](api.md) for the contract each one carries.
- `boot.NewHTTPServer` sets `Addr`, `Handler`, and HTTP/1.1 only (`Protocols.SetHTTP1(true)`). It sets no read, write, or idle timeout. The drain budget and the downstream/query timeouts are the time bounds.

## Shutdown

- `internal/app/server/` catches SIGINT and SIGTERM, shields `http.ErrServerClosed`, and drains in-flight requests within `DRAIN_TIMEOUT`. An incomplete drain returns an error and the process exits on it.
- The deferred lifecycle drain then runs the registered closers in reverse registration order — geo (when enabled), Redis, Postgres, observability — under one shared 5s context. A lifecycle close error logs and changes nothing; the HTTP drain verdict alone decides the exit path.

## Precedence on conflict

Code wins. This service has no `docs/` tree; the README records migration and payment-replay operations only. Report a code-versus-README conflict; do not rewrite code to match a stale README.

[Back to the briefing](../SKILL.md)
