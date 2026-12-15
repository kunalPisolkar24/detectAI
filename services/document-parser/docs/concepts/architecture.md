# Architecture

Stateless extractor: PDF, DOCX, or TXT in as multipart upload, JSON text out. No database, queue, or cache. Scale by running more instances.

Not running yet? Start with [Quick Start](../getting-started/quickstart.md).

## Module map

```text
app/
├── main.py            FastAPI app: versioned router, boot lifespan, middleware
├── boot/              lifespan + wiring: resolve config, wire pipeline, flush on shutdown
├── api/               pure routes: router.py → v1/router.py → v1/routes (probes, extract)
├── middlewares/       x-api-key guard, request telemetry bracket
├── handlers/          extract controller, transport refusals, probes
├── processing/        DocumentProcessingService (validate, then extract)
│   ├── validation/    admission: sniff, container check, bounds
│   └── extraction/    strategies, deadline, cleaning, cap
├── config/            dev/prod planes, typed Settings
└── observability/     OTel facade or NullObservability
```

Direction: `api` declares routes → `middlewares` guard → `handlers` bound/delegate/shape → `processing` validates and extracts. `config` and `observability` serve boot and requests. `processing` imports no HTTP types.

Next: who may call → [HTTP API](../reference/http-api.md) · what gets in → [Validation](validation.md) · where text comes from → [Extraction](extraction.md) · what boot reads → [Configuration](../getting-started/configuration.md) · where signals go → [Observability](observability.md).

## One request

```mermaid
sequenceDiagram
    autonumber
    participant C as caller
    participant MW as middlewares<br/>key guard, then telemetry bracket
    participant H as extract handler<br/>(bounded read, multipart, verdict mapping)
    participant P as processing<br/>DocumentProcessingService
    participant V as validation
    participant X as extraction

    C->>MW: POST /api/v1/extract<br/>multipart file + x-api-key
    MW->>MW: constant-time key compare
    MW-->>C: 401 if missing or invalid (generic, not recorded)
    MW->>MW: telemetry bracket opens (in-flight +1)
    MW->>H: request
    H->>H: read the body up to limit + 1
    H-->>C: 413 if the read proves a breach (recorded: too_large)
    H->>H: parse multipart, take the file field
    H-->>C: 422 malformed form or missing field (recorded: malformed)
    H->>P: process bytes
    P->>V: validate bytes
    V-->>P: sniffed mime or a typed verdict (413/415/422, recorded)
    P->>X: extract bytes with the sniffed mime
    X->>X: deadline · strategy · cleaning · cap
    X-->>P: ExtractionResult or a typed verdict (504/422, recorded with duration)
    P-->>H: ProcessedDocument or a typed verdict
    H-->>C: 200 JSON, or verdict mapped to 413/415/422/504
    MW->>MW: bracket closes (in-flight -1)
```

The handler never parses documents. It bounds the read, delegates bytes to `DocumentProcessingService`, and maps typed verdicts to HTTP ([verdicts.py](../../app/handlers/extract/verdicts.py)).

## Runtime model

- No worker pool, no executor. Extraction is a direct synchronous call in the request.
- One deadline per request: `Deadline` from `PROCESSING_BUDGET_SECONDS` (default 10 s, monotonic clock), checked between PDF pages and DOCX paragraphs. Overshoot is at most one step.
- Bounds cap the work regardless of the clock: 1,000 PDF pages, 30 MiB unpacked DOCX, 1,000,000 output chars (defaults).
- Deadline breach returns 504. No work continues behind an abandoned request.

## Boot

```mermaid
graph LR
    START(["start"]) --> LIFESPAN["FastAPI lifespan"]
    LIFESPAN --> CFGC["resolve the config plane → Settings"]
    CFGC --> OBS["build observability<br/>(null build without the OTel gate)"]
    OBS --> WIRE["build validation + extraction services<br/>from the settings' bounds and knobs"]
    WIRE --> SERVE["app serves requests"] --> END(["end"])
    CFGC -->|"bad credential or knob"| FAIL["boot fails fast"] --> END
```

Settings, observability, and the processing service are built once in the lifespan and stored on `app.state`. Nothing is re-resolved per request. On shutdown, observability drains (traces → metrics → logs).

## Probes

| Path | Answer |
|------|--------|
| `GET /api/v1/health` | 200 `{"status":"ok"}` |
| `GET /api/v1/ready` | 200 `{"status":"ready"}` |

Both are open (no key). The image defines no HEALTHCHECK; compose adds one against `/api/v1/health`, and the load rig overrides its thresholds.
