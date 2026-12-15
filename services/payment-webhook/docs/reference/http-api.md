# HTTP API

Wire contract. Errors are JSON `{"error": "…"}`. No metrics endpoint — observability is OTel push ([Observability](../concepts/observability.md)).

## Endpoints

| Method + path | Auth | Purpose |
|---------------|------|---------|
| `POST /api/v1/webhook/paddle` | `Paddle-Signature` required | Verify + queue one Paddle delivery |
| `GET /api/v1/health` | open | Liveness: `200 {"status":"ok"}` |
| `GET /api/v1/ready` | open | Readiness: `200 {"status":"ready"}` |

Probes answer 200 whenever the process serves HTTP — they check nothing. 404/405 are gin framework defaults (plain text), untouched.

## POST /api/v1/webhook/paddle

| Input | Rule |
|-------|------|
| `Paddle-Signature` | `ts=<unix-seconds>;h1=<hex>` (either segment order); HMAC-SHA256 over `<ts>:<raw-body>` with `PADDLE_WEBHOOK_SECRET`, constant-time compare; `ts` within ±5 min of now. Any failure → 401 generic |
| Body | read bound `min(MAX_BODY_BYTES, 256 KiB) + 1` bytes; more → 413 before auth; broken stream → 400 |
| Body content | raw Paddle JSON, forwarded byte-for-byte on success |
| Envelope (after signature) | `event_id`, `event_type` non-blank strings; `occurred_at` RFC3339; `data` an object — else 422 naming fields |

No other auth headers are read. A 401 never carries `WWW-Authenticate`; there is no 429.

## Decision map

```mermaid
graph LR
    START(["start: the delivery arrives"]) --> B{"body over the<br/>read bound?"}
    B -->|"yes"| R413["413"]
    B -->|"stream breaks"| R400["400"]
    B -->|"clean bytes"| SIG{"Paddle-Signature<br/>verifies?"}
    SIG -->|"any failure class"| R401["401"]
    SIG -->|"verified"| AGREE["the envelope stage decides"]
    R413 --> END(["end"])
    R400 --> END
    R401 --> END
```

```mermaid
graph LR
    START(["start: a verified body"]) --> E{"the core envelope<br/>fields present?"}
    E -->|"no"| R422["422 + missing fields"]
    E -->|"yes"| META["count received + advisories,<br/>open the app span"]
    META --> PUB{"enqueue within<br/>the 5 s budget?"}
    PUB -->|"accepted"| R200["200 + queued"]
    PUB -->|"fault or throttle"| R503["503 + Retry-After"]
    PUB -->|"budget dead"| R503T["503 + Retry-After<br/>(the timeout verdict)"]
    PUB -->|"anything unexpected"| R500["500"]
    R422 --> END(["end"])
    R200 --> END
    R503 --> END
    R503T --> END
    R500 --> END
```

Order is bound → signature → envelope → publish: one delivery gets one verdict. (Budget shown at its 5 s default; `PUBLISH_BUDGET` changes it.)

## Status codes

| Code | When | Body |
|------|------|------|
| 200 | SQS accepted the `SendMessage` | `{"status":"queued"}` |
| 400 | Body unreadable during bounded read | `{"error":"request body is unreadable"}` |
| 401 | Signature missing/malformed/stale/tampered (indistinguishable) | `{"error":"unauthorized"}` |
| 413 | Body over the effective bound | `{"error":"request body exceeds 262144 bytes"}` (limit = bound; 262144 at defaults) |
| 422 | Envelope check failed | `{"error":"payload rejected by the envelope check","missing":["occurred_at"]}` |
| 503 | Queue unavailable, throttled, or budget exceeded | `{"error":"queue unavailable","retryable":true}` + `Retry-After: <ceil(PUBLISH_BUDGET seconds)>` (5 at default) |
| 500 | Unexpected publish error (unmapped SQS API code etc.) | `{"error":"unexpected error"}` |

## Next

- **[Validation](../concepts/validation.md)** — gate rules behind each verdict
- **[Delivery](../concepts/delivery.md)** — the queue message behind a 200
- **[Testing](../guides/testing.md)** — suites pinning this table
