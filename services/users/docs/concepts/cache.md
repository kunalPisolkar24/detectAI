# Cache

Redis is a disposable overlay in three roles: **read-through cache** for users/sessions/subscription lists (with negative markers), **coordination** (fill locks + in-process singleflight), and the **rate limiter**. Postgres stays the source of truth — a cache fault never fails an RPC: reads degrade to Postgres, locks fall through unprotected, and the limiter fails open. Boot is the same story: an unreachable Redis is logged and the service serves on Postgres alone, reconnecting lazily; only a malformed endpoint fails boot.

Key builders live in `internal/platform/cache/keys`. Every data key is `users:<resource>`; the JSON store adds up to 15% random TTL jitter on `Set` (locks use exact `SETNX` TTLs), and a value that fails to decode is treated as a miss.

## Keys

| Key pattern | Value | TTL | Serves | Invalidated by |
|-------------|-------|-----|--------|----------------|
| `users:user:<id>` | envelope `{v:1, user}` | 1h | `GetMe`, login's user load, OAuth user reads | profile update, email-verified set, logout family, payment invalidate |
| `users:email:<sha256-16hex(email)>` | user id (pointer string) | 1h | `GetUserByEmail` (OAuth link/register branches) | register / register-oauth |
| `users:session:<id>` | envelope `{v:2, e:epoch, l:lookup}` | min(5m, until expiry) | session interceptor validation | revoke (delete + negative mark), epoch roll (mismatch = miss) |
| `users:session_epoch:<user_id>` | epoch uuid string | 24h | `LogoutAll` generation check | overwritten by each `LogoutAll` |
| `users:nf:<resource>` | marker `"1"` | 1m | negative cache: unknown user/email/session | successful write to that resource, or TTL |
| `users:subscription:<user_id>` | envelope `{v:1, subscriptions}` (empty list cached too) | 5m | payment reads, usage premium check | payment apply/sweep per affected user |
| `users:geo:<ip>` | `{country_code, city}` | 24h | session geo enrichment | TTL only |
| `users:session_touch:<id>` | unix seconds | 6h | activity-touch throttle | TTL only |
| `users:lock:<resource>` | lock token (32 hex) | `LOCK_TTL` | fill/write stampede protection | token-guarded release (Lua `GET`+`DEL`) |
| `users:rate_limit:<identity>:<scope>` | `redis_rate` GCRA state | ≤ 1 period | read/write budgets | TTL only |

Credentials are the exception: `GetCredentialsByEmail` consults only the negative marker, then always reads Postgres (Argon2 verify needs the fresh hash; positive caching would serve stale hashes). Session entries are re-validated on every hit: envelope version, not revoked/expired, and epoch equality with `session_epoch:<user>` (absent epoch = `""`, matching entries written before any `LogoutAll`).

## Read and write paths

```mermaid
graph TB
    START(["start: a cached read"]) --> NEG{"negative marker<br/>present?"}
    NEG -->|"yes"| NF["answer not-found / invalid token"] --> ENF(["end: not-found / invalid token"])
    NEG -->|"no"| HIT{"cache hit, decodes,<br/>and still valid?"}
    HIT -->|"yes"| SERVE["serve from cache"] --> EHIT(["end: served from cache"])
    HIT -->|"no"| FLIGHT["singleflight (in-process)<br/>then fill lock, re-read cache"]
    FLIGHT --> PG["read Postgres<br/>(QUERY_TIMEOUT)"]
    PG -->|"found"| FILL["fill key + jittered TTL"] --> EPG(["end: Postgres-filled value"])
    PG -->|"not found / invalid"| MARK["write negative marker (1m)"] --> ENF
    PG -->|"error"| ERR["propagate the Postgres error<br/>(cache fault alone never reaches here)"] --> EERR(["end: typed error"])
```

Writes go to Postgres first (inside the resource's fill lock for user/session/subscription mutations), then the key is deleted — best-effort: a delete fault is logged and the TTL bounds staleness. Lock contention retries with jittered backoff (10 attempts, 20ms→250ms), then runs **without** the lock; a locker fault does the same immediately. The singleflight coalescer collapses same-process duplicates before Redis is even consulted.

Two deliberate quirks, both pinned by the load rig:

- **Foreign revoke poisons briefly.** `RevokeSession` always deletes the session key and writes the 1m negative marker, even when the SQL revoke updated zero rows (foreign session id) — the victim's live session is refused until the marker expires.
- **`LogoutAll` does not delete session keys.** It rotates the epoch instead; cached entries then mismatch on epoch and fall through to the lock/Postgres path, which re-reads as revoked.

## Cache plane

```mermaid
classDiagram
    class Store {
        <<interface>>
        +Get(ctx, key, into)
        +Set(ctx, key, value, ttl)
        +Delete(ctx, keys...)
    }
    class RedisStore
    class Locker {
        <<interface>>
        +Acquire(ctx, key, ttl) token
        +Release(ctx, key, token)
    }
    class RedisLocker
    class Limiter {
        <<interface>>
        +Consume(ctx, identity, scope, limit)
    }
    class RedisLimiter
    class Coalescer {
        <<interface>>
        +Do(ctx, key, fn)
    }
    class FlightGroup
    class Policy {
        +TTL: Duration
        +MaxAttempts: int = 10
        +BaseDelay 20ms
        +MaxDelay 250ms
    }
    class Plane {
        +Store: Store
        +Locker: Locker
        +Limiter: Limiter
    }
    class Client {
        +New(endpoint)
        +Raw() +Ping() +Disconnect()
    }
    Store <|.. RedisStore
    Locker <|.. RedisLocker
    Limiter <|.. RedisLimiter
    Coalescer <|.. FlightGroup
    RedisLocker o--> Policy : Execute() retries, then runs unlocked
    Plane o--> Store
    Plane o--> Locker
    Plane o--> Limiter
    RedisStore o--> Client
    note for Client "redis:// gets a standalone client, rediss:// a cluster client (ElastiCache Serverless rejects standalone with MOVED) - 5s dial, context deadlines on"
    note for RedisStore "JSON get/set with +15% TTL jitter - decode failure is a miss, deletes are single-key (no CROSSSLOT)"
    note for RedisLocker "SETNX with a random token - a stale holder cannot delete another caller's lock"
    note for RedisLimiter "redis_rate GCRA, burst = budget, 250ms deadline - the interceptor fails open on error"
    note for FlightGroup "in-process singleflight - collapses duplicates before they reach Redis"
    note for Policy "lock.Execute: acquire, jittered retry, then run without the lock - Redis faults degrade, never refuse"
```

Packages: `client`, `keys`, `store`, `lock`, `limiter`, `coalescer`, `setup`. `setup.New` builds the plane and returns a disconnect func for the lifecycle drain; its ping is diagnostic only. `Null` store/locker/limiter exist as test fakes — boot never installs them (an unreachable Redis keeps the real, lazily-reconnecting plane).

## See also

- [Request Flow](request-flow.md) · [Auth and Sessions](auth-and-sessions.md) · [Data Model](data-model.md)
