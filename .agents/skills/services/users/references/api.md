# API: the users.v1 contract from the caller's side

Use this file for RPC contract decisions. The proto files in `proto/users/` are the wire contract for the six services below; the vendored `proto/chats/` and `proto/inference/` files are their payload types. This file states the runtime rules around them.

## The thirty-five RPCs

| Service | RPCs | Shape |
|---|---|---|
| `AuthService` | `Register`, `Login`, `OAuthSignIn` | Unary; each returns `AuthSession{session_id, user}` |
| `UserService` | `GetMe`, `GetUsage`, `Logout`, `LogoutAll`, `ListSessions`, `RevokeSession`, `UpdateProfile`, `ListLinkedAccounts`, `LinkOAuthAccount`, `Cleanup` | Unary. `Cleanup` returns `deleted` |
| `PaymentService` | `GetSubscription`, `ListTransactions`, `ListPaymentMethods`, `GetTransactionInvoiceURL`, `CancelSubscription`, `PauseSubscription`, `ResumeSubscription`, `RemoveScheduledChange` | Unary; mutations proxy Paddle and merge the result |
| `PaymentWorkerService` | `IngestEvent`, `ProcessBatch`, `Sweep`, `Cleanup` | Unary; the scheduler/workers contract, below |
| `ChatService` (facade) | the eight `chats.v1` RPCs | Unary pass-through to the chats service |
| `InferenceService` (facade) | `Detect`, `AnalyzeDocument` | `Detect` unary; `AnalyzeDocument` server-streaming — the only streaming RPC |

## Identity headers

- `x-api-key` is the only credential carrier and rides every RPC. The API-key interceptor constant-time compares it against the configured `API_KEY`; a missing key is a mismatch. Missing and wrong keys answer the same `unauthenticated` code, and the refusal records `reason=api_key`.
- `X-Session-Id` carries the session id returned by `Register`, `Login`, or `OAuthSignIn`. Twenty-seven procedures require it: every `UserService` RPC except `Cleanup`, all facade chats/inference RPCs, and all `PaymentService` RPCs.
- The eight API-key-only procedures are the three `AuthService` RPCs, the four `PaymentWorkerService` RPCs, and `UserService.Cleanup`. They authenticate on `x-api-key` alone and never read a session.
- Identity never comes from a request field. The user id comes from the session row the auth interceptor resolved, placed in context and read via `auth.UserIDFrom`. No RPC message carries an owner field; a handler that finds no user id answers `unauthenticated`.
- A missing, unparsable, revoked, or expired session answers `unauthenticated` and records `reason=session`. Keep the collapse; do not distinguish the classes to callers.

## Interceptor chain as contract

Order is telemetry, API key, client info, user auth, session activity, rate limit, handler — each with its streaming counterpart where one exists. Each behaviour is part of the contract:

- Telemetry is outermost and has a streaming twin. It opens the procedure span, records every outcome including inner refusals, and on a panic records `internal`, closes the span, and re-raises. The streaming duration covers the whole stream.
- API key runs before any session, datastore, or limiter work, so a bad key answers `unauthenticated` without touching Postgres or Redis.
- Client info derives IP, user agent, browser, OS, and device type once: `X-Client-IP`, else first `X-Forwarded-For`, else `X-Real-IP`, else the peer; `X-Client-User-Agent`, else `User-Agent`. Register/login sessions persist it.
- User auth resolves the session through the cache-aside session reader and refuses revoked or expired rows. There is no RPC timeout interceptor; bounds come from query and downstream timeouts.
- Session activity is unary-only and best-effort: behind a 6h cached throttle key it touches `last_seen_at` and slides `expires_at` to `now + SESSION_TTL`, capped at `created_at + SESSION_MAX_LIFETIME`. A fault logs and the call proceeds. Streaming calls never touch.
- Rate limit selects scope per procedure: read for `GetMe`, `GetUsage`, `ListSessions`, `ListLinkedAccounts`, `GetChat`, `ListChats`, `GetChatHistory`; write for `Register`, `Login`, `OAuthSignIn`, `Logout`, `LogoutAll`, `RevokeSession`, `UpdateProfile`, `LinkOAuthAccount`, the chats writes, and both inference RPCs. `PaymentService`, `PaymentWorkerService`, and `UserService.Cleanup` are unlisted and unlimited.
- Rate-limit identity is `u:` plus a 16-hex SHA-256 prefix of the user id when authenticated, else `ip:` plus the same digest of the client IP. A refusal answers `resource_exhausted` with `retry-after-ms`, `x-ratelimit-limit`, and `x-ratelimit-remaining` metadata. The check fails open. See [data](data.md).

## Error mapping

`internal/handlers/apierrors/` maps domain outcomes to Connect codes in exactly one place:

| Outcome | Code | Rule |
|---|---|---|
| `ErrOAuthVerification`, `ErrInvalidCredentials`, `ErrInvalidToken` | `unauthenticated` | `authentication failed`; verification also sets `oauth-error=verification_failed` |
| `ErrOAuthEmailUnverified` / `ErrOAuthEmailMismatch` | `failed_precondition` | `oauth-error` is `email_unverified` / `email_mismatch` |
| `ErrOAuthProviderLinked` | `already_exists` | `oauth-error=provider_linked` |
| `ErrEmailTaken`, `ErrConflict` | `already_exists` | Duplicate register or linked identity |
| `ErrNotFound` | `not_found` | Missing or another owner's row, one code |
| `ErrInvalidInput`, password `ErrTooLong` | `invalid_argument` | Includes malformed payment ingest payloads |
| `ErrLimitExceeded` | `resource_exhausted` | Definitive usage-limit refusal from the inference gate |
| `ErrUnavailable` | `unavailable` | Unreachable source, classified in the repository or client |
| Anything else | `internal` | One generic message. No internal detail crosses the wire |

- Auth, session, and rate-limit refusals set their own codes in their interceptors. No other layer sets `unauthenticated` for those classes.
- `GetTransactionInvoiceURL` maps `ErrInvoiceUnavailable` to `failed_precondition` in the handler. Subscription mutations map `ErrSubscriptionLocked` to `failed_precondition` (`subscription operation not allowed`) in the handler, before the generic table.
- Facade handlers map downstream errors through `apierrors.Downstream`: the Connect code is preserved and the message replaced with the generic message for that code; an unknown code becomes `unavailable`. A local `ErrLimitExceeded` bypasses that mapping into the table above.
- Null downstream clients answer `unavailable`. An unset chats/inference URL or Paddle key installs the `Null`, never a dial error at boot.

## Auth and session lifecycle

- `Register` lowercases the email, requires non-empty email and password of at most 1024 bytes, hashes with Argon2id, and inserts user, credential identity, and session in one Postgres function. A duplicate email answers `already_exists`.
- `Login` collapses unknown email, missing credential, and wrong password into `unauthenticated` (`ErrInvalidCredentials`). `OAuthSignIn` collapses verification failure the same way, but answers `failed_precondition` for an unverified email.
- Google proof is an `id_token` (RS256, Google issuer, audience `GOOGLE_CLIENT_ID`); GitHub proof is an `access_token` whose primary verified email is used. The provider selects which proof field is read; the other is ignored.
- `Logout` revokes the caller's current session only; `LogoutAll` revokes every session and rotates the session epoch. `RevokeSession` is owner-scoped in SQL. `UpdateProfile` requires both name parts non-empty after trim, at most 50 runes each.
- Sessions expire at `SESSION_TTL` from creation/slide and never past `SESSION_MAX_LIFETIME` from creation. Cleanup deletes expired sessions and sessions revoked over 7 days ago. See [data](data.md).

## Payment caller contract

- Reads are owner- and environment-scoped in SQL. `GetSubscription` returns the entitled subscription in the configured environment when one exists, else the most recently occurred row, else an empty view — never `not_found`.
- `ListTransactions` defaults to the visible status set, page size 20 capped at 100, offset pagination with `total_count`. Unknown statuses, a bad environment, or `billed_from >= billed_to` answer `invalid_argument`.
- Mutations (`Cancel`, `Pause`, `Resume`, `RemoveScheduledChange`) validate against the stored row first — a locked state answers `failed_precondition` — then call Paddle and merge its subscription shape into the view. They write no payment row themselves; the ensuing webhook events do.
- `GetTransactionInvoiceURL` answers `not_found` for a missing or foreign transaction (one code, no existence leak), `failed_precondition` when no invoice is available, and `unavailable` when Paddle is unconfigured or unreachable.

## Worker contract: scheduler and workers

- `IngestEvent` requires `event_id`, `event_type`, `environment` (`sandbox`/`production`), `occurred_at`, and a non-empty `payload`; a present `user_id` must parse as a UUID. Violations, and structurally invalid payloads, answer `invalid_argument` before insert. Workers treat that code as a permanent drop; a successful ingest acks inserted or duplicate, and every other failure stays queued for redelivery. The `inserted` verdict is the duplicate signal: `false` on a repeat `event_id`, and workers discard it so a duplicate still acks.
- `ProcessBatch{batch_limit, lease}` requires `1 <= batch_limit <= 10000` and `lease > 0`, else `invalid_argument`. The response counters are `applied`, `stale`, `ignored`, `retried`, `orphaned`, summed over one claim-process loop. The scheduler's `PAYMENT_BATCH_TIMEOUT` must stay shorter than its `PAYMENT_BATCH_LEASE` (defaults 90s against 120s), or events are reclaimed mid-call.
- `Sweep{environment, batch_limit, sweep_time}` requires a valid environment and non-zero `sweep_time`; the caller sends its configured `PADDLE_ENVIRONMENT`, which must match this service's. It returns `canceled`.
- `PaymentWorkerService.Cleanup{older_than, batch_limit}` deletes terminal events past retention and returns `deleted`. `UserService.Cleanup{batch_limit}` deletes expired sessions and returns `deleted`. The two cleanups are distinct RPCs on distinct services; do not conflate them.

## Open surfaces

- `/api/v1/health` and `/api/v1/ready` need no identity header. Ready pings Postgres within 2s and answers 503 `{"status":"database unreachable"}` on failure.
- There is no reflection and no grpchealth surface. A client must carry the proto schema; nothing on this port lists it.
- One port speaks Connect over HTTP/1.1 inbound — JSON for unary RPCs, Connect frames for the single streaming RPC. There is no h2c or native-gRPC listener inbound; the outbound inference client speaks native gRPC over HTTP/2.

[Back to the briefing](../SKILL.md)
