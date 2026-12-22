# Cache

Redis is a disposable read-through overlay. MongoDB is the source of truth. Keys carry the `chats:` prefix on a shared instance; the `redis_rate` limiter prefixes its keys `rate:`. A cache fault never fails an RPC.

## Keys

| Key pattern | Value | TTL | Serves | Invalidated by |
|-------------|-------|-----|--------|----------------|
| `chats:chat:<id>` | chat meta (owner, title, timestamps) | 10m | ownership check + `GetChat` | append, analysis, rename, delete |
| `chats:chat:<id>:head` | first ~50 messages + next cursor | 10m | first page of history | append, analysis, delete |
| `chats:user:<id>:chats` | sidebar summaries, newest-first (first page, up to 201 rows) + next cursor | 5m | `ListChats` first page | create, append, analysis, rename, delete |
| `rate:chats:rate_limit:<id>:<scope>` | GCRA arrival time (TAT) | ≤ 1 period | rate limiter | TTL only |
| `chats:lock:<resource>` | fill-lock token | `LOCK_TTL` (10s) | stampede protection | token-guarded `DEL` on release |
| `chats:nf:user:<owner>:chat:<id>` | not-found marker (`"1"`) | 1m | skip Mongo for an unknown chat | successful write to that chat (or TTL) |

Rate limiting: `redis_rate` GCRA — one arrival-time value per owner+scope, burst = the configured per-minute budget, continuous refill at `budget/minute`. 250 ms deadline, fails open. See [Request Flow](request-flow.md).

Every `store.Set` adds up to 15% random TTL jitter, so keys written together do not expire in one instant. Limiter TTL is bounded by `redis_rate` (≤ one period); fill locks keep the exact `LOCK_TTL`.

A cold read has two stampede guards: in-process singleflight collapses same-process duplicates before Redis; the survivor takes the distributed lock, re-reads the cache, then fills from Mongo. Other replicas retry the lock with jittered backoff, then re-read. A locker fault or exhausted retries falls through to the unprotected read — Redis still never fails an RPC. Lock resources are distinct per shape: `chat:<id>`, `chat:<id>:head`, `user:<owner>:chats`.

A `not_found` lookup writes the 1m negative marker, keyed by **owner + chat id**, so one owner's miss never hides a chat from its owner. Both the pre-lock read and the in-lock re-read consult it. Successful writes clear it. Empty lists and head pages are cached as empty values (no marker needed); cursor pages stay uncached.

## Read and write paths

```mermaid
graph TB
    START(["start: an RPC needs data"]) --> KIND{"read or write?"}
    KIND -->|"read: meta, list, first page"| HIT{"Redis hit<br/>and decodes?"}
    HIT -->|"yes"| SERVE["serve from cache<br/>ownership rechecked on meta"] --> END(["end"])
    HIT -->|"no"| WARM["read Mongo, warm the key"] --> END
    KIND -->|"read: cursor page"| MONGO["read Mongo directly<br/>cursors never touch Redis"] --> END
    KIND -->|"write"| FIRST["write Mongo first"] --> DEL["DEL the affected keys<br/>best-effort"] --> END
    DEL -.->|"a DEL fault is logged and absorbed - the TTL bounds staleness"| END
```

A value that fails JSON decode is treated as a miss, re-read from Mongo, and overwritten. That is why keys carry no version segment and the shared instance is never flushed.

## Cache plane

```mermaid
classDiagram
    class Cache {
        <<interface>>
        +Chat(ctx, id)
        +PutChat(ctx, chat)
        +ChatList(ctx, owner)
        +PutChatList(ctx, owner, page)
        +Head(ctx, id)
        +PutHead(ctx, id, page)
        +InvalidateMeta(ctx, id)
        +InvalidateChat(ctx, id)
        +InvalidateOwner(ctx, owner)
        +Missing(ctx, owner, id)
        +MarkMissing(ctx, owner, id)
        +ClearMissing(ctx, owner, id)
    }
    class Client {
        -client: redis.UniversalClient
        +New(endpoint)
        +Connect(ctx, endpoint)
        +Raw()
        +Ping(ctx)
        +Disconnect(ctx)
    }
    class Store {
        <<interface>>
        +Get(ctx, key, into)
        +Set(ctx, key, value, ttl)
        +Delete(ctx, keys...)
    }
    class Entries {
        -store: Store
        +12 cache operations
    }
    class keys {
        <<package>>
        +ChatKey(id)
        +ChatHeadKey(id)
        +OwnerChatsKey(owner)
        +RateLimitKey(owner, scope)
        +LockKey(resource)
        +FlightKey(kind, resource)
        +MissKey(resource)
        +ChatLookupResource(owner, id)
    }
    class NullEntries
    class Locker {
        <<interface>>
        +Acquire(ctx, key, ttl) token
        +Release(ctx, key, token)
    }
    class Coalescer {
        <<interface>>
        +Do(ctx, key, fn)
    }
    class FlightGroup
    class Plane {
        +Entries: Cache
        +Limiter: Limiter
        +Locker: Locker
    }
    Cache <|.. Entries
    Cache <|.. NullEntries
    Coalescer <|.. FlightGroup
    Entries o--> Store
    Entries ..> keys : every key carries a TTL
    note for Client "New parses the endpoint without dialing - 5s dial timeout, context deadlines on; Raw hands the driver to store, limiter and lock"
    note for Store "JSON get/set/delete - a value that fails to decode is a miss, and every Set jitters its TTL by up to 15%"
    note for NullEntries "all reads miss, all writes no-op - a test fake only; boot never installs it"
    note for Locker "SETNX plus a token-guarded Lua release - SETNX failure means the lock is held"
    note for FlightGroup "in-process singleflight - collapses duplicates before they reach Redis"
    note for keys "prefix chats: · meta/head 10m · list 5m · negative 1m · rate TAT ≤ 1 period · lock LOCK_TTL"
```

The prefix lives in `internal/platform/cache/keys`, never as a client-level prefix (Lua scripts would miss it). Packages: `client`, `keys`, `store`, `entries`, `limiter`, `lock`, `coalescer`, `setup`.

## Limiter and lock

```mermaid
classDiagram
    class Limiter {
        <<interface>>
        +Consume(ctx, owner, scope, limit) Decision
    }
    class Redis {
        -rate: redis_rate.Limiter
        -timeout: Duration
        +Consume(ctx, owner, scope, limit) Decision
    }
    class Decision {
        +Allowed: bool
        +Limit: int
        +Remaining: int
        +RetryAfter: Duration
        +ResetAfter: Duration
    }
    class Null {
        +Consume() Decision
    }
    class RedisLocker
    class NullLocker
    class Plane {
        +Entries: Cache
        +Limiter: Limiter
        +Locker: Locker
    }
    class setup {
        <<package>>
        +New(ctx, endpoint) (Plane, disconnect, error)
    }
    Limiter <|.. Redis
    Limiter <|.. Null
    Locker <|.. RedisLocker
    Locker <|.. NullLocker
    setup ..> Plane : returns the real plane; a malformed endpoint is the only fatal
    note for Redis "limiter.Redis wraps redis_rate - GCRA with Redis TIME and burst = limit"
    note for Redis "250ms deadline · PerMinute(limit) · Redis failures surface as errors and fail open"
    note for Decision "RetryAfter is the wait for the next call; ResetAfter gates refusal logs until the bucket recovers"
    note for Null "always allows - a Redis fault must never surface as resource_exhausted"
    note for RedisLocker "SETNX with a random token - release only deletes the key when the token still matches"
    note for NullLocker "always acquires - a cache fault never blocks a read"
    note for setup "a malformed endpoint fails boot; an unreachable Redis warns and returns the real plane on a client that reconnects by itself"
```

## Failure semantics

- **Boot:** `setup.New` builds the client without dialing (a malformed endpoint fails the boot), then pings diagnostically within its own 5 s budget. Unreachable Redis → warn and continue on the real plane; the client reconnects by itself. Null entries/limiter/locker are test fakes — boot never installs them.
- **Protocol by scheme:** `redis://` → standalone client (local Docker); `rediss://` → cluster client seeded with the endpoint (ElastiCache Serverless). Deletes issue one `DEL` per key — no multi-key command spans cluster slots.
- **Runtime:** every cache fault is absorbed (warn log + metric, never a failed RPC). Limiter faults fail open within the 250 ms deadline, so a stalled Redis costs 250 ms, not the socket timeout.

## See also

- [Data Model](data-model.md) · [Request Flow](request-flow.md) · [Observability](observability.md)
