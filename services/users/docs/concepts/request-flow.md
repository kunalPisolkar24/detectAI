# Request Flow

One chain for all 37 RPCs (36 unary + `AnalyzeDocument` streaming). The gin-contrib/zap access log (health/ready probes skipped) and recovery wrap the engine; when telemetry is wired, `otelgin` is attached by `observability.Wire` first so its span brackets a recovered panic. Six Connect mounts share one interceptor list, outermost first (streaming counterparts behave as no-ops on unary calls and vice versa):

| Order | Interceptor | Job | Refusal |
|-------|-------------|-----|---------|
| 1 | telemetry | opens the procedure span, records the answer on the way out (panics count as `internal`, then re-raise) | never refuses |
| 2 | api key | `x-api-key` constant-time compare | `unauthenticated` |
| 3 | client info | parses IP + user-agent into context (no refusal) | never refuses |
| 4 | user auth | `X-Session-Id` → user id in context, on the 27 session procedures only | `unauthenticated` |
| 5 | session activity | throttled session touch (unary only; streaming skips it) | never refuses — faults logged |
| 6 | rate limit | `read` / `write` scope per procedure | `resource_exhausted` + retry metadata |

The eight api-key-only procedures — `AuthService` (3), `PaymentWorkerService` (4), `UserService.Cleanup` — skip step 4. Steps 5–6 also skip procedures with no session/limit scope (all payment reads/mutations, the worker service, and `Cleanup` are not rate-limited). The handler then reads the owner and client info from context, the service validates, and errors map once to Connect codes. Cache misses coalesce (singleflight), take a Redis fill lock, re-read the cache, then query Postgres — [Cache](cache.md).

## Admission

```mermaid
graph TB
    START(["start: an RPC arrives"]) --> SPAN["telemetry opens the span"]
    SPAN --> KEY{"x-api-key matches?"}
    KEY -->|"no"| RAUTH1["record api_key refusal"] --> EAUTH(["end: unauthenticated"])
    KEY -->|"yes"| SESS{"procedure requires<br/>a session?"}
    SESS -->|"no"| LIMIT
    SESS -->|"yes"| LIVE{"session id parses, exists,<br/>not revoked, not expired?"}
    LIVE -->|"no"| RAUTH2["record session refusal"] --> EAUTH
    LIVE -->|"yes"| TOUCH["session activity touch<br/>(throttled 6h, best-effort)"] --> LIMIT
    LIMIT{"rate budget left<br/>in the procedure scope?"} -->|"no"| RRATE["resource_exhausted<br/>+ retry-after-ms"] --> ERATE(["end: resource_exhausted"])
    LIMIT -->|"yes"| VALID{"payload fields valid?"}
    VALID -->|"no"| RINV["invalid_argument"] --> EINVAL(["end: refused with a typed code"])
    VALID -->|"yes"| OK["service runs:<br/>cache read-through, Postgres write, invalidate"] --> EOK(["end: 200 + resource or outcome"])
    LIMIT -.->|"Redis fault"| VALID
```

Two soft spots: a Redis fault makes the rate-limit check **fail open** (RPC proceeds, fault logged), and a cache/lock fault never fails an RPC. Session resolution itself reads through the session cache (epoch-checked) before Postgres — [Auth and Sessions](auth-and-sessions.md), [Cache](cache.md).

## Admission conversation

```mermaid
sequenceDiagram
    autonumber
    participant C as caller
    participant T as telemetry interceptor
    participant K as api-key interceptor
    participant U as user-auth interceptor
    participant A as session activity
    participant L as rate-limit interceptor
    participant H as handler
    participant S as service
    participant R as cache + repository

    C->>T: RPC + x-api-key (+ X-Session-Id)
    T->>T: TrackRPC - span opens
    T->>K: next
    K->>K: constant-time key compare
    K->>U: next (or unauthenticated)
    U->>U: session procedures only - resolve user id
    U->>A: next, user id + client info in context
    A->>A: touch throttled by session_touch key (unary)
    A->>L: next, or resource_exhausted
    L->>L: Consume(identity, scope, limit) - 250ms deadline
    L->>H: next
    H->>S: validated use case, owner from context
    S->>R: cache read-through / Postgres write / invalidation
    R-->>S: the stored result
    S-->>H: domain result
    H-->>T: Connect code + resource
    T->>T: RecordRPC + span closes with final status
    T-->>C: response
    note over T,L: refusals from the key, session, and limiter are counted - telemetry sits outside them
```

## The Connect faces

Handlers are thin: extract `UserIDFrom(ctx)` (written by the session interceptor — the only identity source) and `ClientInfoFrom(ctx)`, call the service, map once. Payment and worker handlers additionally validate the envelope (`event_id`, `event_type`, `occurred_at`, non-empty payload, `sandbox|production`) before the service sees it. A nil service (never wired by boot) answers `unimplemented`. Proto↔domain mapping lives in each handler's `mapper.go`.

```mermaid
classDiagram
    class AuthInterceptor {
        +NewAPIKeyInterceptor(apiKey, telemetry)
        +NewUserAuthInterceptor(sessions, telemetry)
        +UserIDFrom(ctx)
        +SessionID(header)
    }
    class ClientInfoInterceptor {
        +Wrap(next)
        +ClientInfoFrom(ctx)
    }
    class SessionActivityInterceptor {
        -touch: SessionToucher
        -cache: Store
        +Wrap(next)
    }
    class RateLimiter {
        -limiter: Limiter
        -limits: Limits
        -gate: logGate
        +Unary() +Streaming()
    }
    class TelemetryInterceptor {
        +Wrap(next) +streaming counterpart
    }
    class toConnectError {
        <<function>>
    }
    class Downstream {
        <<function>>
    }
    AuthInterceptor ..> toConnectError : local errors map once
    RateLimiter ..> toConnectError : resource_exhausted + metadata
    AuthInterceptor o--> ClientInfoInterceptor : user id lands in context after client info is parsed
    SessionActivityInterceptor o--> RateLimiter : touch runs before the limiter, faults logged only
    note for AuthInterceptor "constant-time compare on x-api-key - missing and wrong are indistinguishable, counted as reason=api_key"
    note for AuthInterceptor "27 procedures require a live session - revoked, expired, unknown, and malformed are one answer: unauthenticated"
    note for ClientInfoInterceptor "X-Client-IP, else first X-Forwarded-For, else X-Real-IP, else peer - X-Client-User-Agent else User-Agent"
    note for SessionActivityInterceptor "skips when a users:session_touch:<id> key (6h) exists - otherwise sets it, then touches Postgres with the sliding TTL capped by max lifetime"
    note for RateLimiter "identity is u:<digest> for authenticated calls, ip:<digest> otherwise - both 16-char SHA-256 prefixes, never raw ids in logs"
    note for TelemetryInterceptor "outermost: a panic records internal, closes the span, and is re-raised for gin.Recovery"
    note for toConnectError "local errors: see the code table below - the wire message is generic, resolution detail never leaks"
    note for Downstream "facade errors keep the downstream code with a generic message - Unknown becomes unavailable"
```

## Error mapping

`handlers/apierrors.ConnectError` maps the service/model vocabulary once; handlers add three local verdicts on top (`invoice unavailable` → `failed_precondition`, `ErrSubscriptionLocked` → `failed_precondition`, envelope `invalid_argument`). Full per-RPC table: [RPC API](../reference/rpc-api.md).

| Domain error | Connect code | Wire meta |
|---|---|---|
| `ErrInvalidCredentials`, `ErrInvalidToken`, session/api-key checks | `unauthenticated` ("authentication failed") | — |
| `ErrOAuthVerification` | `unauthenticated` | `oauth-error: verification_failed` |
| `ErrOAuthEmailUnverified` / `ErrOAuthEmailMismatch` | `failed_precondition` | `oauth-error: email_unverified` / `email_mismatch` |
| `ErrOAuthProviderLinked`, `ErrEmailTaken`, `ErrConflict` | `already_exists` | `oauth-error: provider_linked` (link case only) |
| `ErrNotFound` | `not_found` | — |
| `ErrUnavailable` | `unavailable` | — |
| `ErrLimitExceeded` (usage gate) | `resource_exhausted` | — |
| `ErrInvalidInput`, `password.ErrTooLong` | `invalid_argument` | — |
| rate-limit refusal (interceptor) | `resource_exhausted` | `retry-after-ms`, `x-ratelimit-limit`, `x-ratelimit-remaining` |
| anything else | `internal` (logged at warn) | — |

Facade handlers (`chats`, `inference`) map through `apierrors.Downstream` instead: the downstream Connect code is preserved with a generic message for that code, `CodeUnknown` becomes `unavailable`, and only `ErrLimitExceeded` goes through the local mapper. See [Downstream Facades](downstream-facades.md).

## Rate-limit scopes

`read` and `write` scopes only (no create scope): reads share `RATE_LIMIT_READ_MAX` (120/min), writes share `RATE_LIMIT_WRITE_MAX` (20/min); the burst equals the per-minute budget (`redis_rate` GCRA, 250ms deadline). 22 of 35 procedures are scoped — all `AuthService`, `UserService` (except `Cleanup`), chats-facade, and inference-facade calls; payment reads/mutations, `PaymentWorkerService`, and `UserService.Cleanup` are unlimited. Refusals log at most once per identity+scope until the budget recovers (bounded 256-slot in-process gate) and log only the digest identity. Per-method scopes: [RPC API](../reference/rpc-api.md).

## See also

- [RPC API](../reference/rpc-api.md) — auth and scope per method, code table
- [Auth and Sessions](auth-and-sessions.md) · [Cache](cache.md) · [Observability](observability.md)
