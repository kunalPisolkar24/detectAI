# Request Flow

Four gates run before any model work. Same gates for both RPCs, in this order: open-method check, `x-api-key`, served model, admission permit. Text admission (blank / over-limit) happens inside prepare, after the permit — so a saturated model sheds even a blank submission with `RESOURCE_EXHAUSTED`.

## The gates

```mermaid
graph LR
    START(["start: gRPC call"]) --> G1{"open method?"}
    G1 -->|"health, dev reflection"| OPEN["dispatch without a key"]
    G1 -->|"no"| G2{"x-api-key matches?"}
    G2 -->|"no"| DENY["UNAUTHENTICATED"] --> END(["end: denied"])
    G2 -->|"yes"| G3{"model served here?"}
    G3 -->|"no"| BAD["INVALID_ARGUMENT"] --> END
    G3 -->|"yes"| G4{"permit free and not draining?"}
    G4 -->|"no"| SHED["RESOURCE_EXHAUSTED"] --> END
    G4 -->|"yes"| WORK["prepare (admission inside), score, aggregate"] --> END(["end: verdict"])
    OPEN --> END
```

Interceptor order (`app/boot/serving/grpc.py`): the OpenTelemetry tracing interceptor is registered first, so it wraps the auth gate — a rejected call still produces a trace. The key comparison uses `hmac.compare_digest` (constant-time). Health (`Check`, `Watch`) is always open; reflection is open only on the dev plane.

## Unary: `Detect`

`Detect` runs the same use case as the stream and returns its final verdict.

```mermaid
sequenceDiagram
    autonumber
    participant C as client
    participant I as auth interceptor
    participant V as servicer
    participant A as DocumentAnalysis
    participant R as ModelRuntime

    C->>I: Detect(text, model_id, x-api-key)
    I->>V: dispatch
    V->>V: normalize model_id (empty means spark; trimmed, lowercased)
    V->>A: analyze(text, model_id)
    A->>A: admit: served model, not draining, permit free
    A->>R: prepare on the preparation pool
    R-->>A: chunks with ids and char spans (blank/over-limit raises here)
    loop each batch
        A->>R: score on the engine pool
        R-->>A: one AI probability per chunk
    end
    A->>A: aggregate the scored regions
    A-->>V: DocumentVerdict
    V-->>C: DetectionResult (0-100 percentages)
    note over A: the permit is released in a finally block, even on cancellation
```

## Streaming: `AnalyzeDocument`

Same work, reported as events. `started` first, `result` last. `progress` is coalesced in the servicer: roughly one event per twentieth of the document, and the final progress event is always sent.

```mermaid
sequenceDiagram
    autonumber
    participant C as client
    participant V as servicer
    participant A as DocumentAnalysis

    C->>V: AnalyzeDocument(text, model_id)
    V->>A: stream(text, model_id)
    A-->>V: started(total_chars, total_chunks)
    V-->>C: started
    loop batches of chunks
        A-->>V: progress(processed, total)
        alt at least one twentieth since the last sent event
            V-->>C: progress
        else coalesced away
            V->>V: keep counting, send nothing
        end
    end
    A-->>V: finished(verdict)
    V-->>C: result(DetectionResult)
    note over V: a client disconnect raises CancelledError and marks the span CANCELLED
```

## Errors on the wire

| Cause | gRPC status | Detail |
| --- | --- | --- |
| Missing or wrong key | `UNAUTHENTICATED` | `Missing or invalid API key` |
| Blank or over-limit text | `INVALID_ARGUMENT` | the reason, capped at 500 chars |
| Unknown or unserved model | `FAILED_PRECONDITION` | the reason, capped at 500 chars |
| Model at capacity (`MAX_CONCURRENT_BATCHES` permits in use) or service draining | `RESOURCE_EXHAUSTED` | the reason, capped at 500 chars |
| Any other failure | `INTERNAL` | `Internal Inference Error` only |

Internal faults are logged with a stack trace (`logger.error(..., exc_info=...)`) and never echoed to the client.

## Draining

SIGTERM or SIGINT sets the stop event. Serving then stops admitting documents, flips health into graceful shutdown, and gives in-flight work a 120-second grace (`SHUTDOWN_GRACE_SECONDS` in `app/boot/serving/constants.py`; Compose allows 130s via `stop_grace_period`). After the server stops, runtimes close and telemetry drains.

```mermaid
graph LR
    START(["start: SIGTERM/SIGINT"]) --> D["analysis.begin_draining()"]
    D --> H["health enters graceful shutdown"]
    H --> W["server.stop(grace=120s)"]
    W --> C["close the runtimes' pools"]
    C --> T["flush spans, metrics, logs"]
    T --> END(["end: shutdown logged"])
```

## Next

- **[Architecture](architecture.md)** — the components these calls cross.
- **[Analysis pipeline](pipeline.md)** — the work inside prepare and score.
- **[RPC API](../reference/rpc-api.md)** — fields and event shapes.
