# RPC API

Contract: `proto/inference/inference_service.proto` (+ `proto/inference/detection.proto`), package `inference.v1`, service `InferenceService`. Pinned semantics: [specification/api-contract.md](../../specification/api-contract.md).

## Methods

| Method | Request | Response |
| --- | --- | --- |
| `Detect` | `DetectRequest` | `DetectionResult` (unary) |
| `AnalyzeDocument` | `AnalyzeDocumentRequest` | stream of `AnalyzeDocumentEvent` |

Both requests carry `text` and `model_id`. `model_id` is trimmed and lowercased; empty selects `spark`. The response echoes the canonical (normalized) key. A model this process does not serve answers `INVALID_ARGUMENT`.

## `DetectionResult`

| Field | Type | Meaning |
| --- | --- | --- |
| `model_id` | string | the model that answered (canonical key) |
| `is_ai_generated` | bool | weighted AI mean ≥ `AI_DETECTION_THRESHOLD` |
| `confidence_score` | float | winner's confidence, 0–100 |
| `ai_confidence` | float | AI confidence, 0–100 |
| `human_confidence` | float | human confidence, 0–100 |
| `highlight_spans` | repeated `HighlightSpan` | one per scored region, in order |

All confidences are percentages rounded to one decimal. `confidence_score` mirrors `ai_confidence` when the document reads as AI, otherwise `human_confidence`. Each `HighlightSpan` carries `char_start`, `char_end`, and its own `ai_confidence`. Offsets are Unicode scalar (Python string) indices into the submitted text, which the service never rewrites.

## Stream events

`AnalyzeDocumentEvent` is a `oneof`, always in this order:

1. `started` — `total_chars`, `total_chunks`;
2. `progress` — `processed_chunks`, `total_chunks`; coalesced to about one event per twentieth of the document, with the last one always sent;
3. `result` — the same `DetectionResult` as `Detect`, last.

## Auth and health

| Method | Key required |
| --- | --- |
| `Detect`, `AnalyzeDocument` | `x-api-key` metadata matching `API_KEY` |
| `grpc.health.v1.Health/Check`, `/Watch` | no |
| `grpc.reflection.v1alpha.ServerReflection/ServerReflectionInfo` (dev only) | no |

A missing or wrong key answers `UNAUTHENTICATED` with detail `Missing or invalid API key`. `Check` reports `SERVING` for `''` and `inference.v1.InferenceService`; unknown service names report `NOT_FOUND`.

## Errors

| Status | When | Detail |
| --- | --- | --- |
| `UNAUTHENTICATED` | bad or missing key | `Missing or invalid API key` |
| `INVALID_ARGUMENT` | blank/over-limit text, unknown or unserved model | reason, capped at 500 chars |
| `RESOURCE_EXHAUSTED` | model at capacity or service draining | reason, capped at 500 chars |
| `INTERNAL` | any other failure | `Internal Inference Error` |

## Codegen

`make proto` generates the Python stubs into `proto/`. The generated `*_pb2.py` and `*_pb2_grpc.py` files are gitignored (the `*_pb2.pyi` type stubs are committed) and are regenerated inside the Docker build, so a fresh checkout needs `make proto` before running outside a container.

## Try it

```sh
grpcurl -plaintext -H "x-api-key: $API_KEY" \
  -d '{"text":"Some text","model_id":"spark"}' \
  localhost:50051 inference.v1.InferenceService/Detect
```

## Next

- **[Request flow](../concepts/request-flow.md)** — how a call is served.
- **[Load rig](../../tests/load/README.md)** — the rejection matrix and stream checks.
