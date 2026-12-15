# API: gRPC edge decisions

Use this file for decisions at the gRPC boundary. The boundary normalizes the model id, delegates text, maps events to the wire, and maps errors to statuses. The boundary scores no text.

## Servicer contract

- `InferenceServiceServicer` in `app/handlers/inference/servicer.py` adapts the generated `InferenceService` contract. The servicer holds no scoring state.
- `Detect` delegates once to `inference_service.detect` and maps the verdict with `to_detection_result`.
- `AnalyzeDocument` consumes the analysis stream and yields started, progress, and result events in the order the stream produces them.
- An unknown analysis event type raises `InferenceError`. The error path maps the fault to `INTERNAL`.

## Authentication interceptor

- `app/boot/serving/grpc.py` registers the observability interceptor first and `ApiKeyAuthInterceptor` second. The telemetry interceptor wraps the auth gate. A rejected call still produces a trace.
- The interceptor reads the first metadata entry whose key matches `x-api-key` case-insensitively.
- A `str` candidate must match the configured key under `hmac.compare_digest`. A bytes candidate denies through the `isinstance` branch. Missing, wrong, and bytes candidates return the identical `UNAUTHENTICATED` abort.
- A non-ASCII string candidate passes the `isinstance` check, then `hmac.compare_digest` raises `TypeError`. The interceptor catches no `TypeError`. The exception propagates out of the interceptor. The handler never runs. No `UNAUTHENTICATED` abort and no `mark_failed` record occur for that call.
- The deny path preserves the handler shape. A streaming handler denies through a streaming behavior. A missing handler denies through a unary behavior.
- Health `Check` and `Watch` pass open in every plane. The reflection method passes open only when the dev plane opens it.

## Model id normalization

- `normalize_model_id` strips whitespace, folds case, and substitutes the default when the result is empty.
- The default is the literal key `spark` in `app/handlers/inference/constants.py`. The default does not read `enabled_models`.
- A spark-disabled process answers an empty `model_id` as an unknown model. The outcome is `INVALID_ARGUMENT`.
- The response echoes the canonical model id. The verdict carries no model id of its own.

## Error mapping

`app/handlers/inference/errors.py` is the only error-to-status translation site.

| Fault | Status | Detail rule |
|---|---|---|
| `InvalidDocument` | `INVALID_ARGUMENT` | Detail is the error text, truncated at 500 characters. |
| `UnknownModelError` | `INVALID_ARGUMENT` | Detail is the error text, truncated at 500 characters. |
| `OverloadedError` | `RESOURCE_EXHAUSTED` | Detail is the error text, truncated at 500 characters. |
| Every other fault | `INTERNAL` | Detail is the fixed generic string in `constants.py`. The detail exposes no internal cause. |

- The mapping logs every `INTERNAL` fault with exception info.
- The mapping calls `mark_failed` with the status name for every mapped fault, including `INTERNAL`.
- Engine faults, aggregation faults, and base preprocessing faults fall into the generic row. Input text and internal paths stay off the wire.

## Cancellation

- Cancellation is not an `Exception`. The handler layer catches `asyncio.CancelledError` separately.
- A cancelled unary call marks the span failed with reason `CANCELLED`, then re-raises.
- A cancelled stream marks the span failed with reason `CANCELLED`, then re-raises.
- The servicer re-raises cancellation without an abort. Cancellation produces no status mapping.

## Response mapping

- Confidences on the wire are percentages: probability × 100, rounded to one decimal.
- `confidence_score` mirrors the winner. An AI verdict mirrors `ai_confidence`. A human verdict mirrors `human_confidence`.
- Highlight spans preserve region order. Each span carries its own percentage.
- Proto field numbers in `proto/inference/` are the wire contract. A field renumber is a breaking wire change.

## Streaming progress

- `should_send_progress` sends the final progress event always.
- A progress event at or below the last sent count never sends.
- Intermediate events send at steps of `total_chunks // 20`, with a minimum step of 1.
- The servicer updates the last-sent count only on a send.

## Health and reflection

- `serve()` sets `SERVING` for the empty service name and for `inference.v1.InferenceService` before `server.start()`.
- No probe handler in this service checks models, pools, config, or observability. A `SERVING` answer proves the health servicer holds the status. A `SERVING` answer proves nothing about model readiness.
- The grpc-health library defaults answer `NOT_FOUND` for a service name with no set status and serve `Watch`. The library behaviour is not service code.
- The dev plane registers reflection for `inference.v1.InferenceService` and opens the reflection method. The prod plane registers no reflection.
- On shutdown the lifecycle calls `begin_draining()`, then `enter_graceful_shutdown()`, then `server.stop()` with the grace in `app/boot/serving/constants.py`.

[Back to the briefing](../SKILL.md)
