# RPC API

`chats.v1.ChatService` on port 8091 (Gin, H2C + HTTP/1.1). One handler negotiates gRPC, gRPC-Web, and Connect JSON. Eight unary RPCs, no streaming. Contract: `proto/chats/*.proto`.

## Authentication

Two headers, set by the caller (the users facade sets both; see `services/users/internal/platform/client/chats`):

| Header | Role |
|--------|------|
| `x-api-key` | service credential vs `API_KEY`, constant-time compare; missing and wrong both → `unauthenticated`, same message |
| `x-user-id` | owner every RPC speaks for; missing → `unauthenticated` |

No `user_id` in any request body. Probes, grpchealth, and reflection are unauthenticated. Every `chat_id` is ownership-checked: missing and not-yours both → `not_found`.

## Surface

| RPC | Returns | Purpose |
|-----|---------|---------|
| `CreateChat` | `Chat` | new chat; title derived from `initial_message` (validated as content, ≤ 100,000 runes; title trimmed to 200 runes) |
| `GetChat` | `Chat` | meta + head page (`messages`, first 50) + `next_cursor` |
| `ListChats` | `ListChatsResponse` | sidebar summaries, newest-first; `limit` default 50, cap 200; keyset cursor paging on `(updated_at, _id)` |
| `RenameChat` | `ChatSummary` | title change; bumps `updated_at` |
| `DeleteChat` | `google.protobuf.Empty` | chat first, then messages; re-delete succeeds |
| `SaveUserMessage` | `Message` | insert-only; duplicate `message_id` replays the stored message |
| `SaveAnalysisMessage` | `Message` | upsert on `message_id`; analysis state machine |
| `GetChatHistory` | `GetChatHistoryResponse` | keyset pages, newest-first; `limit` default 50, cap 200 |

Request fields (proto): `CreateChatRequest{initial_message}` · `GetChatRequest{chat_id}` · `ListChatsRequest{limit, cursor}` · `RenameChatRequest{chat_id, title}` · `DeleteChatRequest{chat_id}` · `SaveUserMessageRequest{chat_id, content, message_id?, created_at?}` · `SaveAnalysisMessageRequest{chat_id, message_id?, created_at?, state, model, source_message_id, error, analysis}` · `GetChatHistoryRequest{chat_id, cursor, limit}`. `?` = optional (server-generated / server-set when absent; `created_at` immutable after insert).

## Wire shapes

```mermaid
classDiagram
    class ChatService {
        <<service>>
        +CreateChat(CreateChatRequest) Chat
        +GetChat(GetChatRequest) Chat
        +ListChats(ListChatsRequest) ListChatsResponse
        +RenameChat(RenameChatRequest) ChatSummary
        +DeleteChat(DeleteChatRequest) Empty
        +SaveUserMessage(SaveUserMessageRequest) Message
        +SaveAnalysisMessage(SaveAnalysisMessageRequest) Message
        +GetChatHistory(GetChatHistoryRequest) GetChatHistoryResponse
    }
    class Chat {
        +id: string
        +title: string
        +created_at: Timestamp
        +updated_at: Timestamp
        +messages: list
        +next_cursor: string
    }
    class Message {
        +id: string
        +chat_id: string
        +role: Role
        +content: string
        +analysis: Analysis
        +created_at: Timestamp
    }
    class Analysis {
        +state: AnalysisState
        +model: Model
        +source_message_id: string
        +error: string
        +result: AnalysisResult
    }
    class AnalysisResult {
        +label: Label
        +confidence: double
        +scores: Scores
        +highlights: list
        +raw: Struct
    }
    class ChatSummary
    class ListChatsResponse {
        +chats: list
        +next_cursor: string
    }
    class GetChatHistoryResponse
    ChatService ..> Chat
    ChatService ..> Message
    Chat o--> Message : head page
    Message o--> Analysis : analysis messages
    Analysis o--> AnalysisResult : completed only
    note for Chat "messages is the head page only - next_cursor chains into GetChatHistory"
    note for Message "content is empty on analysis messages - the payload split is real"
    note for Analysis "state decides which field is set: result on completed, error on failed"
```

Enums: `Role` (`ROLE_USER`, `ROLE_ASSISTANT`), `Model` (`MODEL_SPARK`, `MODEL_FLARE`), `AnalysisState` (`RUNNING`, `COMPLETED`, `FAILED`, `CANCELLED`), `Label` (`AI`, `HUMAN`) — each with an `_UNSPECIFIED` = 0 that validation rejects. The web BFF derives its views from the one `Analysis`: `analysisStatus` = subdoc minus `result`, `analysis` = `result`, `analysisLink` = state/model/source triplet.

## One call, end to end

```mermaid
sequenceDiagram
    autonumber
    participant B as users facade
    participant H as Connect handler
    participant S as ChatService
    participant D as MongoDB

    B->>H: SaveAnalysisMessage + headers + message id
    H->>H: verify key, read owner, check write budget
    H->>S: validate the state payload
    S->>D: upsert on message_id
    D-->>S: stored message
    S->>S: invalidate chat + owner keys
    S-->>H: Message
    H-->>B: 200 + Message, or a Connect code
    note over B,D: the same message id is re-sent across state transitions - every repeat is safe
```

## Pagination

Keyset on `(created_at, _id)` descending. Empty cursor = first page; pass `next_cursor` back verbatim; empty `next_cursor` = end. Cursor is opaque base64 over `{chat_id, t, i}`; malformed or foreign-chat → `invalid_argument`. No `has_more` flag. `ListChats` pages the same way on `(updated_at, _id)` descending: empty `cursor` = first page, empty `next_cursor` = end of the list, malformed cursor → `invalid_argument`. Its cursor carries only `{t, i}` — no owner binding — because every page is scoped by the caller's `user_id` filter, so a foreign cursor can only reposition within that caller's own list. Cursor decoding is strict in both directions: unknown fields, trailing payload, or the other RPC's cursor shape → `invalid_argument`.

| Call (limit 3, m1…m10) | Returns |
|------------------------|---------|
| `GetChatHistory(chat1)` | m10, m9, m8 + `cursor_C1` |
| `GetChatHistory(chat1, C1)` | m7, m6, m5 + `cursor_C2` |
| `GetChatHistory(chat1, C2)` | m4, m3, m2 + `cursor_C3` |
| `GetChatHistory(chat1, C3)` | m1 + empty cursor |

## Rate limiting

Per-owner GCRA bursts on all eight procedures (defaults; config keys in [Configuration](../getting-started/configuration.md)):

| Scope | Procedures | Default |
|-------|-----------|---------|
| `read` | `GetChat`, `ListChats`, `GetChatHistory` (shared) | 600/min |
| `create` | `CreateChat` | 10/min |
| `write` | `RenameChat`, `DeleteChat`, `SaveUserMessage`, `SaveAnalysisMessage` (shared) | 60/min |

Redis key: `rate:chats:rate_limit:{owner}:{scope}` (`redis_rate` prefix + `keys.RateLimitKey`). Over-limit → `resource_exhausted` with `retry-after-ms`, `x-ratelimit-limit`, `x-ratelimit-remaining` metadata. Redis loss fails open. Daily/business quotas stay at the BFF/users layer — chats does burst protection only. Order matters: telemetry outermost, auth before limiting, so unauthenticated calls never reach a counter but refusals still count.

## Errors

| Condition | Connect code |
|-----------|--------------|
| `x-api-key` missing/wrong, or `x-user-id` missing | `unauthenticated` |
| Validation (empty/oversize content or title, missing `source_message_id`, bad state/model, `COMPLETED` without result, `FAILED` without error), malformed/foreign cursor | `invalid_argument` |
| Chat missing or not owned; message id bound to another chat | `not_found` |
| Analysis write into a terminal state that is not an identical replay | `failed_precondition` |
| Mongo network/timeout fault | `unavailable` |
| Burst budget spent | `resource_exhausted` (+ retry metadata) |
| RPC exceeds 8 s | `deadline_exceeded` |
| Anything else, incl. recovered panic | `internal` |

Redis never fails an RPC: reads degrade to Mongo, invalidations are absorbed, limiter fails open.

## Probes and reflection

| Path | Auth | Answer |
|------|------|--------|
| `GET /api/v1/health` | open | 200 `{"status":"ok"}` |
| `GET /api/v1/ready` | open | 200 `{"status":"ready"}`, or 503 if Mongo does not answer within 2 s |
| `/grpc.health.v1.Health/` | open | grpchealth for `chats.v1.ChatService` |
| `/grpc.reflection.v1*/ServerReflection/` | open | schema only; HTTP/2 only (HTTP/1.1 → 505) |

```sh
grpcurl -plaintext localhost:8091 list
```

## See also

- [Request Flow](../concepts/request-flow.md) · [Data Model](../concepts/data-model.md)
