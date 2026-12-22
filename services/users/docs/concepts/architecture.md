# Architecture

Thirty-five unary ConnectRPCs plus one server-streaming RPC over Gin/HTTP1. Postgres is the source of truth; Redis is a disposable overlay for cache, locks, and rate limiting. No worker pool, no queue consumer, no cron of its own — payment ticks (`ProcessBatch`, `Sweep`, cleanups) and session cleanup are caller-driven RPCs; scale is more replicas.

Wire contract: [RPC API](../reference/rpc-api.md). Run it first: [Quick Start](../getting-started/quickstart.md).

## Module map

```text
cmd/
├── api/main.go            calls internal/app/boot.Run
└── healthcheck/main.go    HTTP probe of /api/v1/ready (container healthcheck)
internal/
├── app/boot/              composition root: config → telemetry → Postgres → Redis plane → clients → services → router
├── app/server/            HTTP server, SIGINT/SIGTERM drain
├── router/                gin engine: probes, six Connect mounts, interceptor chain (no reflection, no grpchealth)
├── handlers/auth/         AuthService (3) + UserService (10), proto↔domain mapping
├── handlers/payments/     PaymentService (8) + PaymentWorkerService (4)
├── handlers/chats/        ChatService facade (8, pass-through)
├── handlers/inference/    InferenceService facade (Detect unary, AnalyzeDocument streaming)
├── handlers/probes/       /api/v1/health, /api/v1/ready
├── handlers/apierrors/    domain/downstream error → Connect code
├── handlers/interceptors/ telemetry · auth (api-key, session) · client info · session activity · rate limit
├── services/              shared contracts (interfaces/inputs/types/errors); auth/, payments/, usage/, chats/, inference/ hold the use cases; auth/cache/, payments/cache/ are the Redis read-throughs
├── repository/            Postgres struct + WithTx/WithSavepoint; auth/, payments/, usage/ stores over sqlc; pgutil/ error mapping
├── platform/db/           pgxpool client, connect + retry; platform/db/sqlc/ generated queries
├── platform/cache/        client · keys · store · lock · limiter · coalescer · setup
├── platform/client/       chats · inference · paddle · geo · device · transport
├── platform/auth/         oauth verifier (Google/GitHub), password (Argon2id)
├── platform/observability/ Telemetry seam (null or OTel), otel/ + adapters/ implementation, pgx tracer, downstream interceptor
├── config/                typed Config, Resolve, dev/prod planes (adapters/, planes/, factories/)
└── models/                sentinel errors; auth/, payments/, usage/ shapes, enums, entitlement rule
database/                  migrations/ (10 paired files, SQL functions + tables) + queries/ (sqlc wrappers) + sqlc.yaml
proto/                     users.v1 contract (.proto) + generated Go; chats/, inference/ vendored by make proto-sync
infra/                     compose stacks, environments/ env templates
tests/                     unit/, integration/, load/ (k6)
```

Dependencies point inward: `handlers` speak the wire against `services` interfaces, `services` own the use cases, `repository` and `platform/cache` own the stores, `models` is shared vocabulary. `config` and `observability` serve all of them. Nothing in `services` knows Connect or pgx driver types — handlers face the `services.*Service` interfaces, the cached readers face the repository interfaces, and every layer faces the `observability.Telemetry` interface.

| Interface | Declared in | Implementation |
|-----------|-------------|----------------|
| `services.AuthService`, `UserService`, `OAuthService` | `internal/services` | `services/auth.AuthService`, `UserService`, `OAuthService` |
| `services.PaymentService`, `UsageService` | `internal/services` | `services/payments.PaymentService`, `services/usage.Service` |
| `services.ChatsService`, `InferenceService` | `internal/services` | `services/chats.Service`, `services/inference.Service` |
| `auth.UserRepository`, `SessionRepository`, `AuthIdentityRepository` | `internal/repository/auth` | `auth.AuthStore` (via cache-aside readers for users/sessions) |
| `payments.*Repository` (customer/address/subscription/transaction/method/event) | `internal/repository/payments` | `payments.PaymentStore` |
| `usage.UsageCounterRepository` | `internal/repository/usage` | `usage.UsageStore` |
| `repository.Transactor` | `internal/repository` | `repository.Postgres.WithTx` (+ savepoints) |
| `store.Store`, `lock.Locker`, `limiter.Limiter`, `coalescer.Coalescer` | `internal/platform/cache/*` | `store/lock/limiter.Redis` + `coalescer.FlightGroup` (boot wires the Redis plane) |
| `chats.Client`, `inference.Client`, `paddle.Client`, `geo.Locator` | `internal/platform/client/*` | real clients, or `Null` when unconfigured |
| `password.Hasher`, `auth.OAuthVerifier` (services seam) | `internal/platform/auth/password`, `internal/services/auth` | `password` (Argon2id), `oauth.Verifier` |
| `db.Database` | `internal/platform/db` | `db.Client` (pgxpool) |
| `observability.Telemetry` | `internal/platform/observability` | `otel.TelemetryService` or `NullTelemetry` |

## Components

```mermaid
classDiagram
    class AuthService {
        <<interface>>
        +Register(ctx, in)
        +Login(ctx, in)
    }
    class UserService {
        <<interface>>
        +GetMe(ctx, id)
        +Logout(ctx, userID, sessionID)
        +UpdateProfile(ctx, userID, first, last)
        +ListSessions(ctx, userID, currentID)
        +RevokeSession(ctx, userID, sessionID)
        +LogoutAll(ctx, userID)
        +Cleanup(ctx, batchLimit)
    }
    class OAuthService {
        <<interface>>
        +SignIn(ctx, in)
        +ListLinkedAccounts(ctx, userID)
        +Link(ctx, in)
    }
    class PaymentService {
        <<interface>>
        +IngestEvent(ctx, event)
        +ProcessBatch(ctx, in)
        +Sweep(ctx, in)
        +Cleanup(ctx, in)
        +GetSubscription(ctx, userID)
        +CancelSubscription(ctx, userID, effectiveFrom)
        +PauseSubscription(ctx, userID, opts)
        +ResumeSubscription(ctx, userID, opts)
        +RemoveScheduledChange(ctx, userID)
    }
    class UsageService {
        <<interface>>
        +Check(ctx, userID)
        +Charge(ctx, userID)
        +Usage(ctx, userID)
    }
    class ChatsService {
        <<interface>>
        +8 pass-through calls
    }
    class InferenceService {
        <<interface>>
        +Detect(ctx, userID, req)
        +AnalyzeDocument(ctx, userID, req) Stream
    }
    class AuthImpl {
        -users: CachedUsers
        -sessions: CachedSessions
        -hasher: Hasher
        -locator: Locator
    }
    class PaymentImpl {
        -tx: Transactor
        -subscriptions: CachedSubscriptions
        -paddle: paddle.Client
        -environment: string
    }
    class UsageImpl {
        -counter: Counter
        -subscriptions: Subscriptions
        -dailyLimit: int
    }
    class ChatFacade {
        -client: chats.Client
    }
    class InferenceFacade {
        -client: inference.Client
        -gate: UsageGate
    }
    class Repository {
        <<interface>>
        +auth, payments, usage stores
    }
    class Postgres
    class CachedUsers
    class CachedSessions
    class CachedSubscriptions
    class Store {
        <<interface>>
        +Get(ctx, key, into)
        +Set(ctx, key, value, ttl)
        +Delete(ctx, keys...)
    }
    class RedisPlane
    class DownstreamClient {
        <<interface>>
        +8 chats calls
        +2 inference calls
    }
    class Telemetry {
        <<interface>>
        +11 recording methods
    }
    class TelemetryService
    class NullTelemetry

    AuthService <|.. AuthImpl
    UserService <|.. AuthImpl
    OAuthService <|.. AuthImpl
    PaymentService <|.. PaymentImpl
    UsageService <|.. UsageImpl
    ChatsService <|.. ChatFacade
    InferenceService <|.. InferenceFacade
    AuthImpl o--> CachedUsers
    AuthImpl o--> CachedSessions
    PaymentImpl o--> CachedSubscriptions
    PaymentImpl o--> Postgres
    UsageImpl o--> CachedSubscriptions
    ChatFacade o--> DownstreamClient : chats.Client (Null when CHATS_URL unset)
    InferenceFacade o--> DownstreamClient : inference.Client (Null when INFERENCE_URL unset)
    InferenceFacade o--> UsageImpl : UsageGate Check/Charge
    Postgres <|.. Repository
    CachedUsers o--> Repository
    CachedUsers o--> Store
    CachedSessions o--> Store
    CachedSubscriptions o--> Store
    Store <|.. RedisPlane
    Telemetry <|.. TelemetryService
    Telemetry <|.. NullTelemetry
    note for AuthImpl "password register/login and OAuth sign-in/link - sessions are rows, never tokens"
    note for PaymentImpl "ingest validation, one-at-a-time claims, savepoint applies, Paddle mutations merge into the reply only"
    note for UsageImpl "fail-open gate; premium is an entitled subscription in PADDLE_ENVIRONMENT"
    note for CachedUsers "cache-aside user + email pointer + negative markers over Postgres"
    note for CachedSessions "session lookup with epoch invalidation (LogoutAll writes a new epoch)"
    note for CachedSubscriptions "subscription lists, 5m TTL - feeds payment reads and the usage premium check"
    note for Telemetry "no OTel import crosses the seam - both realizations satisfy the same methods"
```

## One RPC

```mermaid
sequenceDiagram
    autonumber
    participant C as caller
    participant I as interceptor chain
    participant H as handler
    participant S as service
    participant R as repository / cache
    participant M as Postgres

    C->>I: RPC + x-api-key (+ X-Session-Id)<br/>users.v1.* via Connect JSON/gRPC-Web
    I->>I: telemetry → api key → client info → session → activity → rate limit
    I-->>C: unauthenticated / resource_exhausted on refusal
    I->>H: dispatch with user id + client info in context
    H->>S: validated input (owner from context, never the body)
    S->>R: cache read-through (singleflight → lock → Postgres fill)
    R-->>S: a hit, or the Postgres-filled value
    S->>M: writes land in Postgres first
    M-->>S: accepted
    S->>R: invalidate the affected keys (best-effort)
    S-->>H: domain result or typed error
    H-->>C: Connect code + resource
    note over I,S: telemetry is outermost - auth and limiter refusals are counted too
```

The handler never touches a driver: extract owner/client-info → call service → map the typed error. Guard sequence: [Request Flow](request-flow.md).

## Boot components

```mermaid
classDiagram
    class boot {
        <<package>>
        +Run()
    }
    class config {
        <<package>>
        +DeploymentFlick()
        +Load()
    }
    class otelobs {
        <<package>>
        +Boot(cfg, flick)
    }
    class db {
        <<package>>
        +ConnectWithRetry(ctx, dsn, interval, tracer)
    }
    class setup {
        <<package>>
        +New(ctx, endpoint) Plane
    }
    class repository {
        <<package>>
        +New(queries, pool)
        +WithTx(ctx, fn)
    }
    class router {
        <<package>>
        +New(deps)
    }
    class server {
        <<package>>
        +Run(srv, drain)
    }
    boot --> config : Load names the typed Config
    boot --> otelobs : Boot, null or wired
    boot --> db : connect with retry (10s boot budget)
    boot --> setup : New returns the plane (ping is diagnostic only)
    boot --> repository : New wraps sqlc over the pool
    boot --> router : New builds the gin engine
    boot --> server : Run with that engine as handler
    note for boot "cmd/api/main.go only calls boot.Run - bootBudget 10s · connectRetryInterval 500ms · disconnectBudget 5s · redisBootBudget 5s"
    note for boot "fails fast on config, Postgres, OAuth verifier, and client construction - an unreachable Redis only degrades"
    note for setup "a malformed Redis endpoint fails boot - connectivity does not; the same client reconnects on its own"
    note for repository "WithTx commits one claim at a time for payment batches - see Payments"
```

Boot also wires, in order: the OAuth verifier (Google JWKS + GitHub endpoints), the geo locator (`Null` unless `GEO_TRACKING_ENABLED`), and the chats/inference/paddle clients (`Null` when their URL/key is unset). No migration runs at boot — schema is applied out-of-band ([Data Model](data-model.md)).

## Route face

```mermaid
classDiagram
    class router {
        <<package>>
        +New(deps)
    }
    class probes {
        <<package>>
        +Health()
        +Ready(database)
    }
    class AuthHandler {
        +Register(ctx, req)
        +Login(ctx, req)
        +OAuthSignIn(ctx, req)
    }
    class UserHandler {
        +GetMe(ctx, req)
        +GetUsage(ctx, req)
        +Logout(ctx, req)
        +LogoutAll(ctx, req)
        +ListSessions(ctx, req)
        +RevokeSession(ctx, req)
        +UpdateProfile(ctx, req)
        +ListLinkedAccounts(ctx, req)
        +LinkOAuthAccount(ctx, req)
        +Cleanup(ctx, req)
    }
    class PaymentHandler {
        +GetSubscription(ctx, req)
        +ListTransactions(ctx, req)
        +ListPaymentMethods(ctx, req)
        +GetTransactionInvoiceURL(ctx, req)
        +CancelSubscription(ctx, req)
        +PauseSubscription(ctx, req)
        +ResumeSubscription(ctx, req)
        +RemoveScheduledChange(ctx, req)
    }
    class WorkerHandler {
        +IngestEvent(ctx, req)
        +ProcessBatch(ctx, req)
        +Sweep(ctx, req)
        +Cleanup(ctx, req)
    }
    class ChatHandler {
        +8 facade RPCs
    }
    class InferenceHandler {
        +Detect(ctx, userID, req)
        +AnalyzeDocument(ctx, userID, req) Stream
    }
    router o--> probes : /api/v1/health and /api/v1/ready
    router o--> AuthHandler : users.v1.AuthService
    router o--> UserHandler : users.v1.UserService
    router o--> PaymentHandler : users.v1.PaymentService
    router o--> WorkerHandler : users.v1.PaymentWorkerService
    router o--> ChatHandler : users.v1.ChatService (facade)
    router o--> InferenceHandler : users.v1.InferenceService (facade)
    note for router "one shared interceptor chain on all six mounts: telemetry → api key → client info → session → activity → rate limit"
    note for router "HTTP/1.1 only (http.Server Protocols) - no reflection, no grpchealth, no RPC timeout interceptor"
```

## Runtime model

- **Synchronous.** Every RPC is a direct call chain — guard → validate → cache read → Postgres → invalidate → answer. Payment work is not a pool: one `ProcessBatch` call claims and processes events one at a time, committing each claim before processing it ([Payments and Usage](payments-and-usage.md)).
- **One port, HTTP/1.1.** Connect serves JSON/gRPC-Web on the same handler; there is no h2c listener and no reflection mount, so clients speak Connect JSON (or gRPC-Web) — the k6 rig does exactly this ([Testing](../guides/testing.md)).
- **No global RPC deadline.** Budgets are per-plane: `QUERY_TIMEOUT` (3s) on cached repository reads, `LOCK_TTL` on fill locks, downstream timeouts on chats/inference/Paddle calls, 250ms on the limiter.
- **Replay-safe writes.** Duplicate ingest answers `inserted:false`; register duplicate email answers `already_exists`; session revoke of a missing/foreign row is a no-op write (see the negative-cache quirk in [Cache](cache.md)).

## Boot and shutdown

```mermaid
graph LR
    START(["start: cmd/api"]) --> FLICK["resolve ENV_TYPE flick"]
    FLICK --> LOAD["config.Load - the typed Config"]
    LOAD --> FAIL["boot fails fast:<br/>named ConfigError"]
    LOAD --> OBS["otel Boot<br/>null or wired"]
    OBS --> PG["Postgres connect + retry<br/>within the 10s budget"]
    PG --> REDIS["Redis setup.New<br/>5s diagnostic ping, unreachable still boots"]
    REDIS --> CLIENTS["OAuth verifier, geo, chats/inference/paddle clients<br/>(Null when unconfigured)"]
    CLIENTS --> SERVE["server.Run on :PORT"]
    SERVE --> SIG["SIGINT / SIGTERM"]
    SIG --> DRAIN["drain in-flight within DRAIN_TIMEOUT"]
    DRAIN --> CLOSE["lifecycle drain in reverse:<br/>geo, redis, postgres, observability (5s shared budget)"]
    CLOSE --> END(["end: exit, teardown errors logged"])
    FAIL --> END
```

Config resolves once at boot, frozen for the process lifetime. On SIGTERM the server drains in-flight requests within `DRAIN_TIMEOUT` (default 5s); then closers run in reverse registration order under one shared 5s budget — teardown errors are logged, never fatal.

## Probes

| Path | Healthy answer |
|------|----------------|
| `GET /api/v1/health` | 200 `{"status":"ok"}` — static, no dependency check |
| `GET /api/v1/ready` | 200 `{"status":"ready"}` — pings Postgres within 2 s; 503 on failure |

Both open (no auth). The compose healthcheck runs the `healthcheck` binary against `/ready` (3s client timeout): interval 30s, start period 10s, 3 retries in `compose.yml`.

## See also

- [Request Flow](request-flow.md) — interceptors, auth, rate limiting, error mapping
- [Cache](cache.md) · [Data Model](data-model.md) · [Observability](observability.md) · [RPC API](../reference/rpc-api.md)
