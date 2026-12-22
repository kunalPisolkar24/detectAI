# HTTP API

Base URL locally: `http://localhost:8000`. Errors: JSON `{"detail": "…"}`. No metrics endpoint — telemetry goes over OTLP ([Observability](../concepts/observability.md)).

## Endpoints

| Method + path | Auth | Purpose |
|---------------|------|---------|
| `POST /api/v1/extract` | `x-api-key` required | multipart upload → extracted text |
| `GET /api/v1/health` | open | liveness: `{"status":"ok"}` |
| `GET /api/v1/ready` | open | readiness: `{"status":"ready"}` |

## POST /api/v1/extract

Multipart form, single `file` field:

```sh
curl -X POST http://localhost:8000/api/v1/extract \
  -H "x-api-key: my-secret-key-16-chars-min" \
  -F "file=@./a-document.pdf"
```

| Input | Rule |
|-------|------|
| Credential | `x-api-key` header only — no `Authorization: Bearer` |
| Body limit | read up to limit + 1 bytes (3 MiB default, `UPLOAD_LIMIT_BYTES`); more → 413 |
| `filename` | metadata only: echoed back, default `"unknown"`; never used by the pipeline |
| Declared `Content-Type` | metadata only: sniffed MIME wins and is reported |

Checks run in order — credential, size, multipart shape, format — so one request gets at most one rejection.

### 200 response

```json
{
  "filename": "a-document.pdf",
  "content_type": "application/pdf",
  "text_length": 15234,
  "text": "…",
  "truncated": false
}
```

| Field | Meaning |
|-------|---------|
| `filename` | as sent, or `"unknown"` |
| `content_type` | sniffed MIME (`application/pdf`, DOCX MIME, or `text/plain`) |
| `text_length` | characters in `text` |
| `text` | extracted, cleaned text |
| `truncated` | true when returned text is incomplete: output cap hit, or unreadable PDF pages skipped |

## Decision map

```mermaid
graph LR
    START(["start: POST /api/v1/extract"]) --> KEY{"x-api-key<br/>valid?"}
    KEY -->|"no"| S401["401"] --> END(["end"])
    KEY -->|"yes"| SIZE{"body over the<br/>upload limit?"}
    SIZE -->|"yes"| S413["413"] --> END
    SIZE -->|"no"| FORM{"well-formed multipart<br/>with a file field?"}
    FORM -->|"no"| S422IA["422"] --> END
    FORM -->|"yes"| SNIFF{"magic sniff"}
    SNIFF -->|"foreign type"| S415["415"] --> END
    SNIFF -->|"bound breached"| S413B["413"] --> END
    SNIFF -->|"container broken"| S422B["422"] --> END
    SNIFF -->|"admitted"| WORK{"the extraction<br/>pipeline"}
    WORK -->|"deadline hit"| S504["504"] --> END
    WORK -->|"unreadable content"| S422C["422"] --> END
    WORK -->|"success"| S200["200 + JSON"] --> END
```

### Transport stage

```mermaid
graph LR
    START(["start: the request arrives"]) --> K{"x-api-key valid?"}
    K -->|"no"| R401["401"] --> END(["end"])
    K -->|"yes"| B{"body over the upload limit?"}
    B -->|"yes"| R413["413"] --> END
    B -->|"no"| F{"well-formed multipart,<br/>a file field present?"}
    F -->|"no"| R422["422"] --> END
    F -->|"yes, admitted onward"| END
```

### Admission + extraction stage

```mermaid
graph LR
    START(["start: admitted bytes"]) --> S{"magic sniff"}
    S -->|"foreign type"| R415["415"] --> END(["end"])
    S -->|"bound breached"| R413["413"] --> END
    S -->|"container broken"| R422["422"] --> END
    S -->|"clean"| WORK{"extract"}
    WORK -->|"deadline hit"| R504["504"] --> END
    WORK -->|"unreadable content"| R422B["422"] --> END
    WORK -->|"success"| R200["200 + JSON"] --> END
```

## Status codes

| Code | When | `detail` |
|------|------|----------|
| 200 | extraction succeeded | JSON object above |
| 401 | `x-api-key` missing or invalid | `invalid or missing API key` (cases indistinguishable) |
| 413 | body over upload limit, or admission bound breached | names the limit, e.g. `the request body exceeds the 3145728-byte upload limit` |
| 415 | sniffed MIME not admitted | `unsupported document type: <sniffed guess>`, e.g. `image/png` |
| 422 | corrupt/undecodable document, or malformed multipart | generic `corrupt or unsupported upload` |
| 504 | processing budget exceeded | generic `the processing budget was exceeded` |
| 500 | unexpected error | framework default |

No 429 or 503 response is implemented.

Next: [Validation](../concepts/validation.md) · [Extraction](../concepts/extraction.md).
