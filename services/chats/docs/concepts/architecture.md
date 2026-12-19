# Architecture

Eight unary ConnectRPCs over Gin. MongoDB is the source of truth; Redis is a read-through overlay. No worker pool, no queue, no streaming RPC — scale is more replicas.

Wire contract: [RPC API](../reference/rpc-api.md). Run it first: [Quick Start](../getting-started/quickstart.md).

## Module map

```text
cmd/
├── api/main.go            calls internal/app/boot.Run
└── healthcheck/main.go    HTTP probe of /api/v1/ready (container healthcheck)
internal/
├── app/boot/              composition root: config → observability → Mongo → repo → cache → service → serve
├── app/server/            HTTP server, SIGINT/SIGTERM drain
├── router/                gin engine: probes, grpchealth, reflection, Connect handler, interceptor wiring
├── handlers/chat/         the 8 RPCs, proto↔domain mapping
├── handlers/probes/       /api/v1/health, /api/v1/ready
├── handlers/apierrors/    domain error → Connect code
├── handlers/interceptors/ telemetry, timeout, auth, rate limit
├── services/              Service interface + inputs; services/chat/ holds the use cases
├── repository/chat/       MongoDB access, keyset cursor, index creation
├── platform/db/           Mongo client, connect + retry
├── platform/cache/        client · keys · store · entries · limiter · lock · coalescer · setup
├── platform/observability/ Telemetry seam (null or OTel), otel/ implementation
├── config/                typed Config, Resolve, dev/prod planes (adapters/, planes/, factories/)
└── models/                sentinel errors; models/chat/ shapes, enums, limits, cursor codec
proto/                     chats.v1 contract (.proto) + generated Go stubs
infra/                     compose stacks, environments/ env templates
tests/                     unit/, integration/, load/ (k6)
specification/             design history — cite it, do not extend it
```

Dependencies point inward: `handlers` speaks the wire, `services` owns use cases, `repository` and `platform/cache` own the stores, `models` is shared vocabulary. `config` and `observability` serve all of them. Nothing in `services` knows Connect or MongoDB driver types — handlers face the `services.Service` interface, layers face the `observability.Telemetry` interface.

The service codes against these interfaces (declared in the platform/repository packages):

| Interface | Declared in | Implementation |
|-----------|-------------|----------------|
| `services.Service` | `internal/services` | `services/chat.ChatService` |
| `chat.Repository` | `internal/repository/chat` | `chat.Mongo` |
| `entries.Cache` | `internal/platform/cache/entries` | `entries.Entries` (+ `Null` test fake) |
| `limiter.Limiter` | `internal/platform/cache/limiter` | `limiter.Redis` (+ `Null` test fake) |
| `lock.Locker` | `internal/platform/cache/lock` | `lock.Redis` (+ `Null` test fake) |
| `coalescer.Coalescer` | `internal/platform/cache/coalescer` | `coalescer.FlightGroup` |
| `db.Database` | `internal/platform/db` | `db.Client` |
| `observability.Telemetry` | `internal/platform/observability` | `otel.TelemetryService` or `NullTelemetry` |

## Components

```mermaid
classDiagram
    class Service {
        <<interface>>
        +CreateChat(ctx, owner, initialMessage)
        +GetChat(ctx, owner, chatID)
        +ListChats(ctx, owner, cursor, limit)
        +RenameChat(ctx, owner, chatID, title)
        +DeleteChat(ctx, owner, chatID)
        +SaveUserMessage(ctx, owner, chatID, id, content, createdAt)
        +SaveAnalysisMessage(ctx, owner, chatID, id, createdAt, analysis)
        +GetChatHistory(ctx, owner, chatID, cursor, limit)
    }
    class ChatService {
        -repo: Repository
        -cache: Cache
        -locker: Locker
        -flights: Coalescer
        -policy: Policy
        -telemetry: Telemetry
    }
    class Repository {
        <<interface>>
        +8 data operations
    }
    class Mongo
    class Cache {
        <<interface>>
        +12 cache operations
    }
    class Entries
    class Limiter {
        <<interface>>
        +Consume(ctx, owner, scope, limit)
    }
    class RedisLimiter
    class Locker {
        <<interface>>
        +Acquire(ctx, key, ttl) token
        +Release(ctx, key, token)
    }
    class Coalescer {
        <<interface>>
        +Do(ctx, key, fn)
    }
    class RedisLocker
    class FlightGroup
    class Database {
        <<interface>>
        +Ping(ctx)
        +Disconnect(ctx)
    }
    class Client
    class Telemetry {
        <<interface>>
        +7 recording methods
    }
    class TelemetryService
    class NullTelemetry
    class NullEntries
    class Null

    Service <|.. ChatService
    Repository <|.. Mongo
    Cache <|.. Entries
    Cache <|.. NullEntries
    Limiter <|.. RedisLimiter
    Limiter <|.. Null
    Locker <|.. RedisLocker
    Coalescer <|.. FlightGroup
    Database <|.. Client
    Telemetry <|.. TelemetryService
    Telemetry <|.. NullTelemetry
    ChatService o--> Repository
    ChatService o--> Cache
    ChatService o--> Locker
    ChatService o--> Coalescer
    ChatService o--> Telemetry
    note for Service "the handler builds against this interface - no proto or driver type crosses it"
    note for Cache "declared in platform/cache/entries - boot wires the Redis-backed Entries"
    note for Locker "declared in platform/cache/lock - singleflight first, then a SETNX lock with a token-guarded release"
    note for Coalescer "declared in platform/cache/coalescer - FlightGroup collapses same-process duplicate reads"
    note for Telemetry "no OTel import crosses the seam - both realizations satisfy the same seven methods"
    note for RedisLimiter "limiter.Redis behind NewRedis - redis_rate GCRA with burst equal to the configured budget"
    note for RedisLocker "SETNX with a random token - a stale holder cannot delete another caller's lock"
    note for NullEntries "a test fake only - boot never installs it; an unreachable Redis keeps the real plane on a lazily reconnecting client and the RPC still serves"
    note for Database "the readiness probe is its only runtime caller - repository.New takes the driver database directly"
```

## One RPC

```mermaid
sequenceDiagram
    autonumber
    participant C as caller (users facade)
    participant I as interceptor chain
    participant H as handler
    participant S as ChatService
    participant R as cache + repository
    participant M as MongoDB

    C->>I: CreateChat / GetChat / ...<br/>x-api-key + x-user-id
    I->>I: open span → 8 s budget → verify key → rate limit
    I-->>C: unauthenticated / resource_exhausted on refusal
    I->>H: dispatch with the owner in context
    H->>S: validate, then call the use case
    S->>R: cache read-through (a cold miss fills from Mongo)
    R-->>S: a hit, or the Mongo-filled value
    S->>M: writes land in Mongo first
    M-->>S: accepted
    S->>R: invalidate the affected keys
    S-->>H: domain result or typed error
    H-->>C: Connect code + resource
    note over I,S: every refusal is counted - the telemetry interceptor is outermost and settles the verdict on the way out
```

The handler never touches a driver: extract owner → call service → map the typed error. Guard sequence: [Request Flow](request-flow.md).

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
    class observability {
        <<package>>
        +Boot(cfg, flick)
        +Wire(t, engine)
    }
    class db {
        <<package>>
        +ConnectWithRetry(ctx, uri, name, interval)
    }
    class repository {
        <<package>>
        +New(ctx, database, telemetry)
    }
    class setup {
        <<package>>
        +New(ctx, endpoint) Plane
    }
    class services {
        <<package>>
        +NewChatService(repo, entries, locker, flights, policy, logger, telemetry)
    }
    class router {
        <<package>>
        +New(db, service, apiKey, limiter, limits, logger, obs)
    }
    class server {
        <<package>>
        +Run(srv, drain)
        -shutdown(srv, drain)
    }
    boot --> config : Load names the typed Config
    boot --> observability : Boot, null or wired
    boot --> db : connect with retry
    boot --> repository : New creates the two indexes
    boot --> setup : New returns the plane, real or degraded
    boot --> services : compose the use cases
    boot --> router : New builds the engine
    boot --> server : Run with that engine as handler
    note for boot "cmd/api/main.go only calls boot.Run - bootBudget 10s · connectRetryInterval 500ms · disconnectBudget 5s · telemetryBudget 15s"
    note for boot "fails fast on config and Mongo connect/index creation - Redis failure only degrades"
    note for repository "an index failure fails the boot - queries must not start against an unindexed collection"
```

## Route face

```mermaid
classDiagram
    class router {
        <<package>>
        +New(database, service, apiKey, limiter, limits, logger, obs)
    }
    class probes {
        <<package>>
        +Health()
        +Ready(database)
    }
    class grpchealth {
        <<package>>
        +NewStaticChecker(service)
    }
    class grpcreflect {
        <<package>>
        +NewStaticReflector(name)
    }
    class ChatServiceHandler {
        <<package>>
        +NewChatServiceHandler(service, interceptors)
    }
    router o--> probes : /api/v1/health and /api/v1/ready
    router o--> grpchealth : the chats.v1.ChatService check
    router o--> grpcreflect : V1 + V1alpha, unauthenticated
    router o--> ChatServiceHandler : the 8 RPCs on a wildcard route
    note for router "otelgin is wired first so its span brackets gin.Recovery"
    note for ChatServiceHandler "interceptors run telemetry → timeout → auth → rate limit → handler"
    note for router "rpcTimeout 8s sits above the driver's 5s server-selection timeout"
```

## Mongo connection

```mermaid
classDiagram
    class Database {
        <<interface>>
        +Ping(ctx)
        +Disconnect(ctx)
    }
    class Client {
        -client: mongo.Client
        -database: mongo.Database
        +Connect(ctx, uri, name)
        +ConnectWithRetry(ctx, uri, name, interval)
        +Database()
        +Ping(ctx)
        +Disconnect(ctx)
    }
    Database <|.. Client
    note for Client "dial + server-selection timeout 5s, then Ping - a failed dial fails the boot"
    note for Client "ConnectWithRetry polls every 500ms until the boot's 10s budget, returning the last error"
    note for Database "the readiness probe is its only runtime caller - repository.New takes the driver database directly"
```

## Runtime model

- **Synchronous.** Every RPC is a direct call chain — guard → validate → cache read → Mongo → invalidate → answer. No goroutine pool serves requests; concurrency across requests is the HTTP server's.
- **One port, H2C + HTTP/1.1.** Connect negotiates gRPC, gRPC-Web, and Connect JSON on the same handler. Reflection is HTTP/2-only (bidirectional stream); an HTTP/1.1 client gets `505`.
- **8 s RPC timeout** (router constant) sits above the driver's 5 s server-selection timeout, so unreachable Mongo answers `unavailable` before the deadline.
- **Replay-safe writes.** Duplicate user-message id returns the stored message; identical analysis replay returns the stored message; re-delete succeeds. See [Data Model](data-model.md).

## Boot and shutdown

```mermaid
graph LR
    START(["start: cmd/api"]) --> FLICK["resolve ENV_TYPE flick"]
    FLICK --> LOAD["config.Load — the typed Config"]
    LOAD --> FAIL["boot fails fast:<br/>named ConfigError"]
    LOAD --> OBS["boot observability<br/>null or wired"]
    OBS --> MONGO["Mongo connect + retry<br/>within the 10 s budget"]
    MONGO --> IDX["create the two indexes"]
    IDX --> CACHE["setup.New<br/>unreachable Redis keeps the real plane"]
    CACHE --> WIRE["build repo → service → router"]
    WIRE --> SERVE["server.Run on :PORT"]
    SERVE --> SIG["SIGINT / SIGTERM"]
    SIG --> DRAIN["drain in-flight within DRAIN_TIMEOUT"]
    DRAIN --> SHUT["telemetry 15 s, then Mongo + Redis 5 s"]
    SHUT --> END(["end: exit, teardown errors logged"])
    FAIL --> END
```

Config resolves once at boot, frozen for the process lifetime. On SIGTERM the server drains in-flight requests within `DRAIN_TIMEOUT` (default 10 s); teardown errors are logged, never fatal.

## Probes

| Path | Healthy answer |
|------|----------------|
| `GET /api/v1/health` | 200 `{"status":"ok"}` — static, no dependency check |
| `GET /api/v1/ready` | 200 `{"status":"ready"}` — pings MongoDB within 2 s; 503 on failure |

Both open (no auth). Compose healthcheck runs the `healthcheck` binary against `/ready`: interval 30 s, compose timeout 10 s, binary client timeout 3 s.

## See also

- [Request Flow](request-flow.md) — interceptors, auth, validation
- [Cache](cache.md) · [Data Model](data-model.md) · [Observability](observability.md) · [RPC API](../reference/rpc-api.md)
