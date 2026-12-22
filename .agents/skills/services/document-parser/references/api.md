# API: edge decisions

Use this file for decisions at the HTTP boundary. The boundary bounds the body, delegates bytes, and translates verdicts. The boundary parses no document.

## Route declarations

- `app/api/router.py` mounts the versioned router under `/api`. `app/api/v1/router.py` mounts routes under `/v1`.
- Each route file calls `add_api_route` with the controller and, for extract, `response_model=ExtractResponse`. A route file holds no logic.
- `app/main.py` adds `RequestTelemetryMiddleware` first and `APIKeyMiddleware` second. The API key middleware runs first per request. The telemetry middleware wraps the handler call.

## Extract controller order

`handlers/extract/extract.py` performs three steps in order: bound, delegate, shape.

1. Read the bound from `app.state.settings.upload_limit_bytes`.
2. Read at most bound + 1 bytes from the request stream. One byte past the bound proves the breach. Abandon the rest of the stream.
3. Raise a 413 `TransportRejection` when the buffered length exceeds the bound. The 413 detail names the bound in bytes.
4. Parse the single `file` field once from the capped body.
5. Delegate the raw bytes to the `DocumentProcessor` contract.
6. Map the processed document and the filename to `ExtractResponse`.

Do not read the full body before applying the bound. Do not parse multipart from the live stream. Do not pass the uploaded filename into processing.

## Multipart refusals

- A missing `Content-Type` header is a malformed upload. Return 422. Do not let Starlette raise a bare `KeyError`.
- Set the multipart parser part bound to bound + 1 bytes.
- Treat a missing `file` field, a non-file `file` field, and a multipart parse failure identically: one malformed refusal, status 422, detail `CORRUPT_DETAIL`.
- Close every uploaded part after reading the `file` part.
- Record malformed refusals with `RejectionReason.MALFORMED`.

## Verdict-to-HTTP mapping

`handlers/extract/verdicts.py` is the only verdict-to-HTTP translation site.

| Verdict | Status | Detail rule |
|---|---|---|
| `UnsupportedTypeError` | 415 | Detail is the verdict message. The message names the diagnosed MIME. |
| `TooLargeError` | 413 | Detail is the verdict message. The message names the exceeded limit. |
| `CorruptDocumentError` | 422 | Detail is `CORRUPT_DETAIL`. The detail names no format and no internal cause. |
| `BudgetExhaustedError` | 504 | Detail is `BUDGET_DETAIL`. The detail names no page and no member. |
| `UnreadableDocumentError` | 422 | Detail is `CORRUPT_DETAIL`. The detail names no format and no internal cause. |

Specific details help the caller fix the upload. Generic details deny the caller internal structure. Keep that split.

## Response shaping

- `mapper.py` sets `content_type` from the sniffed `DocumentMime` on the processed document. Never copy `content_type` from the upload.
- `mapper.py` sets `filename` to `"unknown"` when the upload filename is empty.
- `mapper.py` computes `text_length` as `len(text)` at shaping time. Do not trust the length from any other layer.
- `dtos.py` field order is the response order. Reorder fields only as a deliberate wire change.

## Probes

- `GET /api/v1/health` returns `{"status": "ok"}`. `GET /api/v1/ready` returns `{"status": "ready"}`. Both handlers return constants.
- Neither probe checks the processing service, the config plane, or observability. A probe returning 200 proves the process serves HTTP. A probe returning 200 proves nothing else.
- Probes require no API key. The protected-path set contains only `/api/v1/extract`.

## Authentication

- Compare the `x-api-key` candidate with `secrets.compare_digest` on UTF-8 bytes.
- Treat a non-ASCII candidate as a mismatch. Return 401. Raise no encoding error.
- Return the identical 401 body for a missing key and for a wrong key: `{"detail": "invalid or missing API key"}`.
- Log missing versus invalid at warning level inside the middleware. The log line states missing or invalid. The response body states neither.

## Telemetry middleware

- Wrap every request in `observability.track_request()`.
- Catch `TransportRejection` only. Record the rejection reason. Serialize `status_code` and `detail` from the rejection.
- Let every other exception propagate. Do not convert unknown exceptions to a generic HTTP response in middleware.

[Back to the briefing](../SKILL.md)
