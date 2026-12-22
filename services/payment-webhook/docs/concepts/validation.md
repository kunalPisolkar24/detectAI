# Validation

Admission gate, in order: bounded read → signature → envelope → publish. Each step runs only if the previous passed, so a delivery gets exactly one verdict.

| Order | Check | Answers |
|-------|-------|---------|
| 1 | Bounded read | 413 too large, 400 unreadable |
| 2 | `Paddle-Signature` HMAC | 401 any failure |
| 3 | Envelope: `event_id`, `event_type`, `occurred_at`, object `data` | 422 naming missing fields |

Everything past the gate never rejects: event-type vocabulary and `data` contents are the worker's interpretation.

## Layer 1 — bounded read

Reads up to **bound + 1** bytes, bound = `min(MAX_BODY_BYTES, 256 KiB)` (env default 1 MiB 1048576, clamped by the router to SQS's 256 KiB message ceiling). The +1 byte proves oversize without consuming the rest. Stream breaks mid-read → 400.

## Layer 2 — Paddle signature

One credential: `PADDLE_WEBHOOK_SECRET`. Header: `Paddle-Signature: ts=<unix-seconds>;h1=<hex>`.

| Piece | Rule |
|-------|------|
| Segments | exactly `ts` and `h1`, either order; duplicates or extras are malformed |
| `ts` | digits only; used verbatim (never reformatted) in the HMAC input |
| `h1` | exactly 64 lowercase hex chars |
| Freshness | `ts` within ±5 minutes of now, absolute — stale or future-dated fails |
| Comparison | HMAC-SHA256 over `<ts>:<raw-body>`, constant-time `hmac.Equal` |
| Failure | one class for missing/malformed/stale/tampered → 401 generic `{"error":"unauthorized"}` |

An empty configured secret also fails every verification (boot already forbids a short secret). A 401 costs the event nothing: Paddle retries non-2xx on its own schedule.

## Layer 3 — envelope gate

Required, with substance: `event_id` and `event_type` non-blank strings, `occurred_at` RFC3339, `data` a JSON object (null fails). Absent, blank, null, and mistyped all count as missing under the field's name; a body that does not parse to an object reports `missing: ["payload"]`. Failure → 422 `{"error":"payload rejected by the envelope check","missing":[...]}` (names sorted), no `Retry-After`.

Advisory only (counter, never a rejection):

- **`notification_id`** absent/blank — Paddle's delivery id; the worker keys idempotency on `event_id`.
- **`addressable_id`** — neither subscription nor customer id resolves (the group ladder's inputs, same parse).

Advisories are computed only when the hard gate passes. Extra top-level keys are ignored.

## Admission flow

```mermaid
graph TB
    START(["start: a webhook arrives"]) --> READ{"body reads<br/>within the bound?"}
    READ -->|"reads beyond the bound"| R413["413 — names the limit"]
    READ -->|"the stream breaks"| R400["400 — unreadable"]
    READ -->|"clean"| HMAC{"signature fresh<br/>and tamper-free?"}
    HMAC -->|"any failure class"| R401["401 — generic"]
    HMAC -->|"verified"| ENV{"the four core fields<br/>carry substance?"}
    ENV -->|"no"| R422["422 — names the fields"]
    ENV -->|"yes"| PASS["the body is published onward"]
    R413 --> END(["end"])
    R400 --> END
    R401 --> END
    R422 --> END
    PASS --> END
```

This is `paddle.Handler.Handle` top to bottom; no alternate ordering exists.

## Admission conversation

```mermaid
sequenceDiagram
    autonumber
    participant H as the paddle handler
    participant V as the validator
    participant E as events
    participant T as telemetry
    participant Q as queue.Service

    H->>V: ReadBounded(body, max)
    V-->>H: the bytes
    H->>V: Verify(header, body)
    V-->>H: nil
    H->>V: CheckEnvelope(body)
    V-->>H: Missing none, Advisory two counters
    H->>E: ParseEvent(body)
    E-->>H: the one Event
    H->>T: RecordReceived(type) and RecordUnknownEventType() when blank
    H->>T: RecordEnvelopeAdvisory(reason) per advisory
    H->>T: TrackProcessing(ctx, type, eventID)
    T-->>H: a request context and the span closer
    H->>Q: Publish(ctx, body)
    Q-->>H: nil or a typed error
    H->>T: RecordPublish(type, status, elapsed)
    note over H,V: too large, malformed, invalid, or missing here - the conversation ends at that row
```

(`RecordUnknownEventType` fires only if the parsed type is blank/`unknown`; after the envelope gate that branch is defensive — a blank `event_type` already answered 422.)

## Advisory check

Envelope and shaping share one parse (`events.ParseEvent`), so the advisory and the group ladder resolve ids identically.

```mermaid
graph LR
    START(["start: a verified body queues"]) --> ADV{"advisory resolution"}
    ADV -->|"notification_id blank or absent"| A1["notification_id: +1"]
    ADV -->|"no subscription id<br/>and no customer id resolved"| A2["addressable_id: +1"]
    A1 --> OK["the delivery stays 200 —<br/>advisories are counters"] --> END(["end"])
    A2 --> OK
```

## Gate shapes

Three plain functions (`ReadBounded`, `Verify` on `Paddle`, `CheckEnvelope`) plus one shared parse. No registry, no base type.

```mermaid
classDiagram
    class Paddle {
        -secret: string
        +Verify(header, body)
    }
    class ErrInvalid
    class ErrBodyTooLarge
    class ErrBodyMalformed
    class EnvelopeIssues {
        +Missing
        +Advisory
    }
    class Event {
        +ID: string
        +Type: string
        +Sub: string
        +Customer: string
        +TransactionID: string
        +OccurredAt: string
        +UserID: string
    }
    note for ErrBodyTooLarge "the bound + 1 read proved it - 413 naming the limit"
    note for ErrBodyMalformed "the stream broke mid-read - 400, generic"
    note for Paddle "HMAC over the raw ts framing, constant-time compared - missing, malformed, stale, and tampered all collapse into ErrInvalid, 401, generic"
    note for EnvelopeIssues "CheckEnvelope fills it in one pass - Missing rejects (422 naming the fields), Advisory only counts"
    note for Event "ParseEvent fills it from the same body - its Sub and Customer fields are what the addressability advisory checks, and shaping reuses the same parse"
    EnvelopeIssues ..> Event : ParseEvent resolves the addressability advisory
```

Bounds are env-configurable and fail closed — see [Configuration](../getting-started/configuration.md). Wire shapes: [HTTP reference](../reference/http-api.md).

## Next

- **[Delivery](delivery.md)** — what a body that passed becomes on the queue
- **[Testing](../guides/testing.md)** — the vectors that pin this flow
