# RPC API

All six services live in package `users.v1` on one port (`8090`, HTTP/1.1, Connect — JSON and gRPC-Web; no reflection). Procedures are addressed `/users.v1.<Service>/<Method>`. Identity is never in the body: `x-api-key` authenticates every RPC, and the 29 session procedures resolve the user from `X-Session-Id` (a session UUID issued by Register/Login/OAuthSignIn). `AnalyzeDocument` is the only streaming RPC (server-streaming Connect).

| Service | RPCs | Auth | Source of truth |
|---------|------|------|-----------------|
| `AuthService` | 3 | api key | Postgres (users, identities, sessions) |
| `UserService` | 10 | api key + session (9); `Cleanup` api-key only | Postgres + usage counter |
| `PaymentService` | 10 | api key + session | Postgres payment rows; Paddle for mutations/invoice |
| `PaymentWorkerService` | 4 | api key only | Postgres `payment_events` inbox |
| `ChatService` (facade) | 8 | api key + session | downstream chats service |
| `InferenceService` (facade) | 2 (1 streaming) | api key + session | downstream inference service, usage-gated locally |

Rate scopes: `R` = read budget (`RATE_LIMIT_READ_MAX`, default 120/min), `W` = write budget (`RATE_LIMIT_WRITE_MAX`, default 20/min), `—` = not limited. Burst equals the per-minute budget; identity is the session user (digest) or client IP — see [Request Flow](../concepts/request-flow.md).

## AuthService

| RPC | Stream | Auth | Rate | Request → Response |
|-----|--------|------|------|--------------------|
| `Register` | unary | key | W | `{email, password, first_name, last_name}` → `AuthSession{session_id, user}` |
| `Login` | unary | key | W | `{email, password}` → `AuthSession` |
| `OAuthSignIn` | unary | key | W | `{provider, id_token \| access_token}` → `AuthSession` (Google needs `id_token`, GitHub needs `access_token`) |

`User` = `{id, email, name, first_name, last_name, image, email_verified, created_at}`. Register duplicates → `already_exists`; bad/empty credentials and too-long passwords → `invalid_argument` (Register) / `unauthenticated` (Login). OAuth failures carry `oauth-error` meta — [Auth and Sessions](../concepts/auth-and-sessions.md).

## UserService

| RPC | Stream | Auth | Rate | Request → Response |
|-----|--------|------|------|--------------------|
| `GetMe` | unary | key+session | R | `{}` → `User` |
| `GetUsage` | unary | key+session | R | `{}` → `Usage{daily_count, total_count, remaining, daily_limit, premium}` (`remaining = -1`, `daily_limit = 0` when premium; `0` limit = unlimited config) |
| `Logout` | unary | key+session | W | `{}` → `Empty` (revokes the header session) |
| `LogoutAll` | unary | key+session | W | `{}` → `Empty` (revokes all + rotates epoch) |
| `ListSessions` | unary | key+session | R | `{}` → `{sessions[]}` live only, current first; `Session` carries client snapshot + `current` flag |
| `RevokeSession` | unary | key+session | W | `{session_id}` → `Empty` (foreign/unknown id is a 200 no-op write; unparseable id → `invalid_argument`) |
| `UpdateProfile` | unary | key+session | W | `{first_name, last_name}` → `User` (both required, ≤ 50 runes each) |
| `ListLinkedAccounts` | unary | key+session | R | `{}` → `{accounts[]}` OAuth identities only |
| `LinkOAuthAccount` | unary | key+session | W | `{provider, proof}` → `{accounts[]}` |
| `Cleanup` | unary | key only | — | `{batch_limit}` → `{deleted}` (1–10000; deletes expired or >7d-revoked sessions) |

## PaymentService

All session-authenticated. `Subscription` / `BillingAddress` / `PaymentTransaction` / `PaymentMethod` shapes are in `proto/users/payments/`; `invoice_available` is computed (invoice number present, `total_minor > 0`, status `billed|completed`).

| RPC | Stream | Auth | Rate | Request → Response |
|-----|--------|------|------|--------------------|
| `GetSubscription` | unary | key+session | — | `{}` → `{subscription}` (current: latest by `last_occurred_at`, entitled wins; field absent when none) |
| `ListTransactions` | unary | key+session | — | `{offset, page_size, statuses[], billed_from, billed_to, invoice_contains, environment}` → `{transactions[], total_count, offset, page_size}` (page default 20, cap 100) |
| `ListPaymentMethods` | unary | key+session | — | `{environment}` → `{payment_methods[]}` (empty environment = all) |
| `GetTransactionInvoiceURL` | unary | key+session | — | `{transaction_id, environment}` → `{url, expires_at}` (foreign/missing → `not_found`; unavailable invoice → `failed_precondition`) |
| `CancelSubscription` | unary | key+session | — | `{effective_from}` → `{subscription}` (`UNSPECIFIED` = next billing period) |
| `PauseSubscription` | unary | key+session | — | `{effective_from, resume_at, on_resume}` → `{subscription}` |
| `ResumeSubscription` | unary | key+session | — | `{immediately \| at, on_resume}` → `{subscription}` (oneof required — neither set → `invalid_argument`) |
| `RemoveScheduledChange` | unary | key+session | — | `{}` → `{subscription}` (no scheduled change → current view unchanged) |
| `GetUpdatePaymentMethodTransaction` | unary | key+session | — | `{}` → `{transaction_id}` (active/past_due only, else `failed_precondition`) |
| `UpdatePaymentAddress` | unary | key+session | — | `{first_line, second_line, region, city, postal_code, country_code}` → `{subscription}` (active/past_due only; `country_code` must be two letters) |

Mutation refusals: locked state → `failed_precondition`, invalid combinations → `invalid_argument`, no Paddle key → `unavailable`, no subscription → `not_found`. Mutations merge Paddle's reply into the response only; Postgres catches up via events — [Payments and Usage](../concepts/payments-and-usage.md).

## PaymentWorkerService

Api-key only, not rate-limited. The caller (workers/scheduler) owns the tick; this service owns no timer.

| RPC | Stream | Auth | Rate | Request → Response |
|-----|--------|------|------|--------------------|
| `IngestEvent` | unary | key | — | `{event_id, environment, event_type, occurred_at, notification_id, source, user_id, customer_id, subscription_id, transaction_id, payload}` → `{inserted}` (idempotent on `event_id`; structurally invalid → `invalid_argument`, nothing stored) |
| `ProcessBatch` | unary | key | — | `{batch_limit, lease}` → `{applied, stale, ignored, retried, orphaned}` (batch 1–10000, lease > 0) |
| `Sweep` | unary | key | — | `{environment, batch_limit, sweep_time}` → `{canceled}` |
| `Cleanup` | unary | key | — | `{older_than, batch_limit}` → `{deleted}` |

## ChatService facade (pass-through)

Types are `chats.v1` (`proto/chats/`). The session user id is forwarded as `x-user-id`; validation/ownership/cursors are the chats service's rules.

| RPC | Stream | Auth | Rate | Request → Response (`chats.v1`) |
|-----|--------|------|------|----------------------------------|
| `CreateChat` | unary | key+session | W | `CreateChatRequest{initial_message}` → `Chat` |
| `GetChat` | unary | key+session | R | `GetChatRequest{chat_id}` → `Chat` (head page) |
| `ListChats` | unary | key+session | R | `ListChatsRequest{limit, cursor}` → `ListChatsResponse{chats[], next_cursor}` |
| `RenameChat` | unary | key+session | W | `RenameChatRequest{chat_id, title}` → `ChatSummary` |
| `DeleteChat` | unary | key+session | W | `DeleteChatRequest{chat_id}` → `Empty` |
| `SaveUserMessage` | unary | key+session | W | `SaveUserMessageRequest{chat_id, content, message_id?, created_at?}` → `Message` |
| `SaveAnalysisMessage` | unary | key+session | W | `SaveAnalysisMessageRequest{chat_id, message_id?, created_at?, state, model, source_message_id, error?, analysis?}` → `Message` |
| `GetChatHistory` | unary | key+session | R | `GetChatHistoryRequest{chat_id, cursor, limit}` → `GetChatHistoryResponse{messages[], next_cursor}` |

## InferenceService facade (usage-gated pass-through)

Types are `inference.v1` (`proto/inference/`). Only `x-api-key` is forwarded downstream; the user id is used locally for the usage gate.

| RPC | Stream | Auth | Rate | Request → Response (`inference.v1`) |
|-----|--------|------|------|-------------------------------------|
| `Detect` | unary | key+session | W | `DetectRequest{text, model_id}` → `DetectionResult{model_id, is_ai_generated, confidence_score, ai_confidence, human_confidence, highlight_spans[]}` |
| `AnalyzeDocument` | **server-streaming** | key+session | W | `AnalyzeDocumentRequest{text, model_id}` → stream of `AnalyzeDocumentEvent{started \| progress \| result}` |

Gate order: `Check` refuses (`resource_exhausted`) before any downstream call; `Charge` lands after a successful `Detect`, or on the first `result` event of a stream. Unconfigured inference → `unavailable` (after the gate passes). See [Downstream Facades](../concepts/downstream-facades.md).

## Error codes

| Code | When |
|------|------|
| `unauthenticated` | missing/wrong `x-api-key`; missing/malformed/unknown/revoked/expired `X-Session-Id`; bad login credentials; OAuth verification failure (`oauth-error: verification_failed`) |
| `invalid_argument` | validation: empty/oversized fields, bad enums/UUIDs/environments, structurally invalid payment events, bad batch limits, unknown OAuth provider/proof shape |
| `already_exists` | duplicate register email; OAuth identity already linked (`oauth-error: provider_linked`) |
| `failed_precondition` | OAuth email unverified/mismatched (`oauth-error: email_unverified` / `email_mismatch`); subscription mutation not allowed in current state; invoice unavailable |
| `not_found` | user/subscription/transaction/method lookups; foreign-owned payment reads answer identically to missing |
| `resource_exhausted` | rate-limit refusal (meta `retry-after-ms`, `x-ratelimit-limit`, `x-ratelimit-remaining`); usage gate (`usage limit exceeded`) |
| `unavailable` | Null chats/inference/Paddle clients; Paddle 429/5xx/transport; Postgres timeouts/retryable errors; downstream `CodeUnknown` |
| `internal` | unmapped service errors (logged at warn with the cause) |
| `unimplemented` | a nil-wired handler (boot never wires nil) |

## See also

- [Request Flow](../concepts/request-flow.md) · [Auth and Sessions](../concepts/auth-and-sessions.md) · [Payments and Usage](../concepts/payments-and-usage.md)
