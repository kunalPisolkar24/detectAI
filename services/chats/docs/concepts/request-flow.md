# Request Flow

One path for all eight RPCs. The gin-contrib/zap access log (health/ready probes skipped) and recovery wrap the engine; `otelgin` (when telemetry is on) is registered first so its span brackets a recovered panic. Four Connect interceptors wrap every RPC, outermost first:

| Order | Interceptor | Job | Refusal |
|-------|-------------|-----|---------|
| 1 | telemetry | opens the procedure span, records the answer on the way out (panics count as `internal`, then re-raise) | never refuses |
| 2 | timeout | 8 s `context.WithTimeout` | `deadline_exceeded` |
| 3 | auth | `x-api-key` constant-time compare, then `x-user-id` present | `unauthenticated` |
| 4 | rate limit | `read` / `create` / `write` scope per procedure | `resource_exhausted` + retry metadata |

The handler then reads the owner from context (written by auth), the service validates, and errors map once to Connect codes. On a cache miss the service coalesces same-process duplicates (singleflight), takes a Redis fill lock, re-reads the cache, then queries Mongo — [Cache](cache.md).

## Admission

```mermaid
graph TB
    START(["start: an RPC arrives"]) --> SPAN["telemetry opens the span"]
    SPAN --> DEAD{"8 s budget still live?"}
    DEAD -->|"no"| RDEAD["deadline_exceeded"]
    DEAD -->|"yes"| KEY{"x-api-key matches<br/>and x-user-id present?"}
    KEY -->|"no"| RAUTH["unauthenticated"]
    KEY -->|"yes"| BUDGET{"burst budget left<br/>in the procedure's scope?"}
    BUDGET -->|"no"| RRATE["resource_exhausted<br/>+ retry-after-ms"]
    BUDGET -->|"yes"| VALID{"payload fields valid?"}
    VALID -->|"no"| RINV["invalid_argument"]
    VALID -->|"yes"| OWN{"chat exists<br/>and is owned?"}
    OWN -->|"no"| RNF["not_found"]
    OWN -->|"yes"| OK["service reads the cache,<br/>writes Mongo, invalidates keys"] --> END(["end: 200 + resource"])
    RDEAD --> END
    RAUTH --> END
    RRATE --> END
    RINV --> END
    RNF --> END
```

Two soft spots: a Redis fault makes the rate-limit check **fail open** (RPC proceeds, fault logged), and a cache fault never fails an RPC. See [Cache](cache.md).

## Admission conversation

```mermaid
sequenceDiagram
    autonumber
    participant C as caller
    participant T as telemetry interceptor
    participant A as auth interceptor
    participant L as rate-limit interceptor
    participant H as handler
    participant S as ChatService
    participant R as cache + repository

    C->>T: RPC + headers
    T->>T: TrackRPC — span opens
    T->>A: next
    A->>A: constant-time key compare, read owner
    A->>L: next, owner in context
    L->>L: Consume(owner, scope, limit) — 250 ms deadline
    L->>H: next, or resource_exhausted
    H->>S: validated use case
    S->>R: cache read-through / Mongo write / invalidation
    R-->>S: the stored result
    S-->>H: domain result
    H-->>T: Connect code + resource
    T->>T: RecordRPC + span closes with final status
    T-->>C: response
    note over T,L: refusals from auth and the limiter are counted too - telemetry sits outside them
```

## The Connect face

Every RPC method calls `OwnerFrom(ctx)` first; the auth interceptor's context value is the only identity source. Proto↔domain mapping lives in `handlers/chat/mapper.go`, one function per shape. Rate-limit refusals carry `retry-after-ms`, `x-ratelimit-limit`, `x-ratelimit-remaining` metadata, are logged at most once per exhausted budget per replica (bounded in-process gate, held until the limiter reports recovery), and log only a 16-char hash of the owner id — never the raw id.

```mermaid
classDiagram
    class Handler {
        -service: Service
        +CreateChat(ctx, req)
        +GetChat(ctx, req)
        +ListChats(ctx, req)
        +RenameChat(ctx, req)
        +DeleteChat(ctx, req)
        +SaveUserMessage(ctx, req)
        +SaveAnalysisMessage(ctx, req)
        +GetChatHistory(ctx, req)
    }
    class TelemetryInterceptor {
        +Wrap(next)
    }
    class TimeoutInterceptor {
        -timeout: Duration
        +Wrap(next)
    }
    class AuthInterceptor {
        -apiKey: string
        +Wrap(next)
        +OwnerFrom(ctx)
        -credentialMatches(expected, candidate)
    }
    class RateLimitInterceptor {
        -limiter: Limiter
        -limits: Limits
        -gate: logGate
        +Wrap(next)
    }
    class logGate {
        -slots: bounded ring
    }
    class Limits {
        +Read: int
        +Create: int
        +Write: int
    }
    class toConnectError {
        <<function>>
    }
    Handler ..> toConnectError : every domain error maps once
    RateLimitInterceptor o--> Limits
    note for AuthInterceptor "ConstantTimeCompare on x-api-key - missing and wrong are indistinguishable"
    note for AuthInterceptor "x-user-id is trusted only because the key authenticated its holder"
    note for RateLimitInterceptor "all eight procedures have a scope - reads share one generous 600/min budget"
    note for TelemetryInterceptor "outermost: a panic records internal, closes the span, and is re-raised for gin.Recovery"
    note for toConnectError "domain errors: not_found · invalid_argument · failed_precondition · unavailable · internal"
```

## Use cases

```mermaid
classDiagram
    class Service {
        <<interface>>
        +8 methods
    }
    class ChatService {
        -repo: Repository
        -cache: Cache
        -locker: Locker
        -flights: Coalescer
        -policy: Policy
        -logger: zap.Logger
        -telemetry: Telemetry
    }
    class ValidationError {
        +Field: string
        +Reason: string
    }
    class cachedChat {
        <<function>>
    }
    class headPage {
        <<function>>
    }
    class invalidateChat {
        <<function>>
    }
    Service <|.. ChatService
    ChatService ..> ValidationError : rejections become a metric
    ChatService o--> cachedChat
    ChatService o--> headPage
    ChatService o--> invalidateChat
    note for ChatService "validation → cache-aside read → repository; writes go to Mongo then invalidate"
    note for cachedChat "ownership is rechecked on a hit - a cached doc from another owner is not_found"
    note for headPage "the first ~50 messages are cached (DefaultHistoryLimit); cursor pages read Mongo"
    note for ValidationError "the field name rides into chats_validation_rejections_total"
```

## Validation and bounds

Pure checks at the service boundary (`internal/models/chat/validation.go`):

| Rule | Limit / condition |
|------|-------------------|
| Title | non-blank, ≤ 200 runes; derived from the initial message on create |
| Chat id | non-blank |
| Message content | non-blank, ≤ 100,000 runes |
| Role | `user` on user messages, `assistant` on analysis messages |
| Analysis | required on analysis messages; `source_message_id` non-blank; state one of four; model `spark` or `flare` |
| State payload | `COMPLETED` requires `analysis`; `FAILED` requires `error` |
| Page limits | history default 50 / cap 200; chat list default 50 / cap 200 |

A rejected field → `invalid_argument` naming the field, and `chats_validation_rejections_total` increments. Malformed or foreign-chat cursor → `invalid_argument` via `ErrInvalidCursor` — [Data Model](data-model.md).

## See also

- [RPC API](../reference/rpc-api.md) — code table, rate-limit scopes
- [Cache](cache.md) · [Observability](observability.md)
