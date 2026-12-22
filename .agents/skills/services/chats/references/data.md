# Data: Mongo truth, the Redis overlay, cursors, and the analysis machine

Use this file for persistence decisions. MongoDB holds the truth. Redis holds disposable copies that any fault may discard.

## Source of truth

- MongoDB collections are `chats` and `messages`, created by the repository's index setup at boot: `chats` on `(user_id, updated_at desc)`, `messages` on `(chat_id, created_at desc, _id desc)`.
- Timestamps are stamped UTC truncated to milliseconds before write, so a returned timestamp matches the stored one.
- Every write lands in Mongo first. Cache fills and invalidations follow the Mongo verdict, never precede it.

## Read-through

- Cold reads share one skeleton in `internal/services/chat/cache.go`: coalesce same-process duplicates with singleflight, take the Redis lock, re-read the cache inside the lock, then fill from Mongo and store the copy.
- Three resources run through it: chat meta, the owner's chat list, and a chat's head page. The cache always stores a full page or list; a smaller request trims the copy and re-encodes the cursor where needed.
- A Mongo `not_found` on chat meta writes a negative marker. Later lookups for that owner and chat answer `not_found` from the marker until it expires or a write clears it.
- The Redis lock uses jittered backoff over a bounded attempt count. On exhaustion or lock fault the fill runs unlocked and logs a warning. Lock TTL comes from `LOCK_TTL` and must outlive the 5s driver selection timeout plus slack, or boot refuses. See [config](config.md).

## Invalidation

Writes invalidate after the Mongo write succeeds. Every invalidation is best-effort and absorbed on fault; the TTL bounds any staleness a failed delete leaves behind.

| Trigger | Deletes | Also clears |
|---|---|---|
| Save user or analysis message, delete chat | chat meta and head page | negative marker, owner's list |
| Rename chat | chat meta | negative marker, owner's list |
| Create chat | nothing | negative marker for the new id, owner's list |

- Deletes run one key per command. A multi-key DEL is rejected by ElastiCache Serverless with CROSSSLOT; single-key deletes work on every topology.
- A cached value that fails to decode counts as a miss. The source re-read overwrites it.

## Failure absorption

- A cache read fault logs a warning and degrades to a miss. A cache write or invalidation fault logs a warning and is absorbed. No cache fault becomes a Connect error.
- Redis unreachable at boot keeps the real plane on a lazily reconnecting client. Only a malformed endpoint fails the boot. Setup never swaps in the null plane; the `Null` realizations of entries, store, limiter, and locker serve tests and degraded wiring, not the boot path.
- The limiter bounds its check at 250ms and fails open on fault. The lock runs unlocked on fault or contention. Both faults log; neither fails the RPC.
- `rediss://` endpoints get a cluster client; `redis://` endpoints get a standalone client. The scheme, not a flag, selects the topology.

## Keys and TTLs

Defined in `internal/platform/cache/keys/`. Stores add up to 15% TTL jitter on write so co-written keys do not expire in one instant.

| Key | Holds | TTL |
|---|---|---|
| `chats:chat:{id}` | chat meta | 10m |
| `chats:chat:{id}:head` | head page | 10m |
| `chats:user:{id}:chats` | owner's list | 5m |
| `chats:nf:user:{owner}:chat:{id}` | negative marker | 1m |

- Rate-limit keys are `chats:rate_limit:{owner}:{scope}`. Lock keys are `chats:lock:{resource}`. Flight keys are process-local and never reach Redis.

## Cursor rules

- History is newest-first on the `(created_at, _id)` keyset. The repository reads `limit + 1` rows; the extra row proves a next page exists and sets `next_cursor` from the last returned row.
- A cursor is base64url JSON `{chat_id, t, i}`. Decoding is strict. An incomplete key, undecodable payload, or a cursor minted for another chat is `ErrInvalidCursor`, answered `invalid_argument`, never a first-page fallback.
- Cursor pages bypass the cache entirely and read Mongo directly. Only the first page (`GetChat`'s head, cursor-less history) runs through the overlay.
- Trimming a cached head page to a smaller limit mints a fresh cursor from the last kept message, so cache and source cursors stay interchangeable.

## Analysis state machine

- States are `running`, `completed`, `failed`, `cancelled`. The last three are terminal. Validation requires a source message id, a valid state, model `spark` or `flare`, a result on `completed`, and an error string on `failed`.
- Saves upsert by message id with at most 3 attempts against the insert race. `created_at` is immutable after first insert; only the `analysis` field advances.
- A terminal stored state accepts an identical replay only, compared including label, scores, confidence, highlights, and the raw payload normalized across BSON and JSON shapes. Any other write is `ErrConflict`.
- An id stored under a different chat is `ErrNotFound`, never an overwrite of the foreign message.
- A successful save bumps the chat's `updated_at`. `DeleteChat` removes the chat, then its messages, with no transaction; re-delete succeeds and another owner's existing chat is `not_found`.

[Back to the briefing](../SKILL.md)
