# Downstream Facades

`ChatService` (8 RPCs) and `InferenceService` (2 RPCs) under `users.v1` are session-authenticated pass-throughs to the chats and inference services. Message types are the vendored `chats.v1` / `inference.v1` types — the facade adds headers, (for inference) the usage gate, and error translation; it adds no validation or storage of its own.

| Facade | Downstream client | Protocol | Identity forwarded | Timeout |
|--------|-------------------|----------|--------------------|---------|
| `ChatService` ×8 | `platform/client/chats` | Connect (default) over HTTP/2 transport | `x-api-key: CHATS_API_KEY`, `x-user-id: <session user uuid>` | `CHATS_TIMEOUT` per call (default 10s) |
| `InferenceService.Detect` | `platform/client/inference` | native gRPC (`WithGRPC`) over HTTP/2 transport | `x-api-key: INFERENCE_API_KEY` only | `INFERENCE_TIMEOUT` (default 60s) |
| `InferenceService.AnalyzeDocument` | same | server-streaming gRPC | `x-api-key` only | none set on the stream client |

Incoming headers are **not** forwarded: each downstream call is a fresh Connect request carrying only the headers above (plus the downstream telemetry interceptor's span). HTTP transport is HTTP/2 for both schemes — TLS for `https://`, prior-knowledge cleartext for `http://` (10s dial).

## Null clients

An unset URL installs a `Null` client instead of failing boot: every call answers Connect `unavailable` ("chats/inference client not configured"), which the handler surfaces as `unavailable`. The pair rules at boot (URL and key together, key ≥ 16 chars) are in [Configuration](../getting-started/configuration.md). The usage gate still runs first on inference: an exhausted user gets `resource_exhausted` even when inference is unconfigured.

## Chats facade

Pure pass-through: the session user id from context becomes `x-user-id`; the request message is forwarded untouched and the response returned untouched (types are `chats.v1` — fields in [RPC API](../reference/rpc-api.md)). No local logic beyond auth, rate limiting (`read`/`write` scopes on the facade's own chain), and error translation. Validation, ownership, and cursor rules are the chats service's.

## Inference facade and the usage gate

`services/inference` wraps both calls in the usage gate (`services/usage` via the `UsageGate` seam):

1. `Check(user)` — premium or unconfigured-limit users pass; over-limit → `resource_exhausted` before any downstream call; store faults fail open.
2. `Detect` — on success, `Charge(user)` records one analysis.
3. `AnalyzeDocument` — returns a wrapping stream that charges **exactly once, when the first `result` event arrives**, before that event is handed upstream; a stream that errors or ends without a result charges nothing.

```mermaid
sequenceDiagram
    autonumber
    participant C as caller (session)
    participant H as InferenceHandler
    participant S as inference facade service
    participant G as usage gate
    participant I as inference client
    participant X as inference service

    C->>H: Detect {text, model_id} / AnalyzeDocument {text, model_id}
    H->>S: userID from session context
    S->>G: Check(userID)
    alt allowance definitively exhausted
        G-->>S: ErrLimitExceeded
        S-->>H: resource_exhausted (no downstream call)
    else allowed (or gate fault - fail open)
        S->>I: Detect / AnalyzeDocument (+ x-api-key)
        I->>X: native gRPC inference.v1.InferenceService
        X-->>I: result / event stream
        opt Detect success, or first result event on a stream
            S->>G: Charge(userID) - failures logged, never fatal
        end
        I-->>C: DetectionResult / streamed events
    end
    note over S,G: premium (entitled subscription) or limit 0 passes Check but still records charges
```

## Error translation

Facade handlers map through `apierrors.Downstream`: the downstream Connect code is preserved with a generic message for that code (`not found`, `invalid argument`, …), `CodeUnknown` becomes `unavailable`, and the one local refusal — `ErrLimitExceeded` from the gate — maps through the local mapper to `resource_exhausted` ("usage limit exceeded"). Null-client failures arrive as `unavailable` and pass through unchanged in code.

## Seams

```mermaid
classDiagram
    class ChatsService {
        <<interface>>
        +8 methods (chats.v1 types)
    }
    class InferenceService {
        <<interface>>
        +Detect(ctx, userID, req)
        +AnalyzeDocument(ctx, userID, req) Stream
    }
    class chatsClient {
        <<interface>>
        +8 methods (userID string, req)
    }
    class inferenceClient {
        <<interface>>
        +Detect(ctx, req)
        +AnalyzeDocument(ctx, req) Stream
    }
    class Stream {
        <<interface>>
        +Recv() event
        +Close()
    }
    class usageStream
    class NullChats
    class NullInference
    class UsageGate {
        <<interface>>
        +Check(userID) error
        +Charge(userID)
    }
    class UsageService
    class ChatServiceImpl {
        -client: chatsClient
    }
    class InferenceServiceImpl {
        -client: inferenceClient
        -gate: UsageGate
    }
    ChatsService <|.. ChatServiceImpl
    InferenceService <|.. InferenceServiceImpl
    ChatServiceImpl o--> chatsClient
    InferenceServiceImpl o--> inferenceClient
    chatsClient <|.. NullChats
    inferenceClient <|.. NullInference
    inferenceClient ..> Stream : streamAdapter wraps the Connect client stream
    Stream <|.. usageStream : charges once on the first result event
    InferenceServiceImpl o--> UsageGate : gate is nil-safe (nil disables both calls)
    UsageGate <|.. UsageService
    note for chatsClient "per-call timeout context; headers x-api-key + x-user-id set in invoke()"
    note for inferenceClient "Detect carries the timeout; AnalyzeDocument sets no client timeout"
    note for NullChats "installed when CHATS_URL is unset - every call answers unavailable"
    note for NullInference "installed when INFERENCE_URL is unset - the gate still runs first"
    note for usageStream "Recv charges before returning the result event; EOF/error without a result charges nothing"
```

## See also

- [Payments and Usage](payments-and-usage.md) — the gate's accounting · [Cache](cache.md) · [RPC API](../reference/rpc-api.md)
