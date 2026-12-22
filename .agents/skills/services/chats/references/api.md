# API: the chats.v1 contract from the caller's side

Use this file for RPC contract decisions. The proto files in `proto/chats/` are the wire contract; this file states the runtime rules around them.

## The eight RPCs

- Chat lifecycle: `CreateChat`, `GetChat`, `ListChats`, `RenameChat`, `DeleteChat`.
- Messages: `SaveUserMessage`, `SaveAnalysisMessage`, `GetChatHistory`.
- Every RPC is unary. No RPC streams. `GetChat` returns one head page of messages plus `next_cursor`; `GetChatHistory` pages the rest.

## Identity headers

- `x-api-key` is the only credential carrier. The auth interceptor constant-time compares it against the configured `API_KEY`. A missing key is a mismatch.
- `x-user-id` names the owner. It is trimmed and must be non-empty. It carries authority only because the API key authenticated its holder.
- Identity never comes from a request field. No RPC message carries an owner field. The handler reads the owner from context via `auth.OwnerFrom` after the auth interceptor runs.
- Missing or wrong key and missing user id all answer `unauthenticated`. Keep the code collapse; do not distinguish the classes to callers.

## Interceptor chain as contract

Order is telemetry, timeout, auth, rate limit, handler. Each interceptor's behaviour is part of the contract:

- Telemetry is outermost. It opens the procedure span, records every outcome including inner refusals, and on a panic records `internal`, closes the span, and re-raises.
- Timeout bounds every RPC at 8s (`rpcTimeout` in `internal/router/constants.go`). A deadline expiry answers `deadline_exceeded`. The budget sits above the driver's 5s server-selection timeout, so an unreachable Mongo answers `unavailable` first.
- Auth runs before rate limiting, so an unauthenticated call never consumes budget and never reaches a limiter counter.
- Rate limit selects scope per procedure: create for `CreateChat`; read for `GetChat`, `ListChats`, `GetChatHistory`; write for `RenameChat`, `DeleteChat`, `SaveUserMessage`, `SaveAnalysisMessage`. An unlisted procedure is not limited.
- Rate limits count per owner per minute. A refusal answers `resource_exhausted` with `retry-after-ms`, `x-ratelimit-limit`, and `x-ratelimit-remaining` metadata.
- The limiter check fails open. A cache fault logs a warning and lets the call through. See [data](data.md).

## Error mapping

`internal/handlers/apierrors/` maps domain outcomes to Connect codes in exactly one place:

| Outcome | Code | Rule |
|---|---|---|
| `models.ErrNotFound` | `not_found` | Missing chat and another owner's chat share this code |
| `models.ErrInvalidCursor` | `invalid_argument` | Malformed, incomplete, or foreign-chat cursor |
| `chatmodels.ValidationError` | `invalid_argument` | Message is `"<field> <reason>"` |
| `models.ErrConflict` | `failed_precondition` | Non-replay write into a terminal analysis state |
| `models.ErrUnavailable` | `unavailable` | Unreachable source, classified in the repository |
| Anything else | `internal` | One generic message. No internal detail crosses the wire |

- Auth refusals answer `unauthenticated` from the auth interceptor. Timeout refusals answer `deadline_exceeded` from the timeout interceptor. Rate-limit refusals answer `resource_exhausted` from the rate-limit interceptor. No other layer sets these codes.
- Validation bounds: title at most 200 runes, content at most 100000 runes, both non-empty after trim. Limits clamp instead of rejecting: history and chat lists default to 50 and cap at 200.

## Ownership at the query

- Every chat-scoped Mongo filter carries the owner: `{_id, user_id}` for chat reads, renames, and deletes, and an ownership probe before message writes and history reads.
- A cached chat rechecks its stored owner against the caller on a hit. A mismatch answers `not_found` without touching Mongo.
- Negative-cache markers are scoped to owner plus chat. One owner's miss never hides a chat from its owner.

## Idempotency and replay

- `SaveUserMessage` is insert-only. A duplicate message id scoped to the same chat returns the stored message unchanged. The same id bound to a different chat answers `not_found`.
- `SaveAnalysisMessage` upserts by message id. `created_at` is set once and never rewritten. A write whose id belongs to another chat answers `not_found`.
- A terminal analysis state (`completed`, `failed`, `cancelled`) accepts only an identical replay, compared field by field including the raw result payload. Any other write answers `failed_precondition`. A non-terminal state advances freely. See [data](data.md).
- `DeleteChat` replays: deleting an already-deleted chat succeeds. Deleting another owner's existing chat answers `not_found`.
- Unspecified proto enums map to empty domain values, and domain validation rejects them as `invalid_argument`. The mapper never invents a default state, model, or label.

## Open surfaces

- `/api/v1/health` and `/api/v1/ready` need no identity header. Ready pings MongoDB within 2s and answers 503 `{"status":"database unreachable"}` on failure.
- The `grpchealth` handler and both reflection versions (v1 and v1alpha) are mounted outside the interceptor chain and need no identity. Reflection serves the schema only, never data.
- One port speaks Connect over HTTP/1.1 JSON and native gRPC over unencrypted HTTP/2. The handler selects by content type; there is no second handler.

[Back to the briefing](../SKILL.md)
