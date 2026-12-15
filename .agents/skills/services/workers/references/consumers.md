# Consumers: registry, one-message mapping, and drop versus retry

Use this file for consumer decisions. One message earns at most one downstream attempt. The drop-versus-retry classification is the contract.

## Consumer contract

- `contracts.Consumer` is `Name() string` plus `Handle(ctx, Message) error`. `contracts.Message` carries `ID`, `SourceARN`, `Body`, and string `Attributes`. No transport type and no receipt handle cross into a consumer.
- `consumers.Registry` routes a queue ARN to one consumer. `NewRegistry` drops any route with an empty ARN or a nil consumer.
- Lambda routes the whole invocation on `Records[0].EventSourceARN` only. An unregistered ARN returns every record as a batch failure and a nil error.
- The payments consumer is the only consumer today. Its `Name()` is `payments`, its queue keys are `PAYMENTS_QUEUE_URL` and `PAYMENTS_QUEUE_ARN`, and its one downstream call is `POST /users.v1.PaymentWorkerService/IngestEvent`.

## One message, one call

- `payments.Handle` maps the message, then issues exactly one `usersclient.IngestEvent` call. It runs no retry loop and sends no second message.
- The `inserted` verdict is discarded. A duplicate event that users declines to insert still acks.
- The processor calls `Handle` sequentially in delivery order under a per-message `INGEST_TIMEOUT` context. A failure records the message id and the batch continues. See [architecture](architecture.md) for placement.

## Mapping rules: `internal/consumers/payments/`

- SQS attributes win over the body envelope for `event_id`, `event_type`, and `occurred_at`. Attribute values are trimmed before use. The body fallback reads exactly those three fields from `payloadEnvelope`; a body that does not decode into them yields no fallback values.
- Required, or the message is unmappable: a non-empty body, a non-empty `event_id`, a non-empty `event_type`, and an `occurred_at` that parses as RFC3339Nano.
- Optional, attribute-only, trimmed before use: `source`, `customer_id`, `subscription_id`, `transaction_id`. Absence omits the field from the request; it never fails the mapping.
- `user_id` is attribute-only and must parse as a UUID. A non-UUID value is omitted with a warning. It never fails the mapping and never falls back to the body.
- The request `Payload` is the message body verbatim; `[]byte` marshals it as base64 on the wire. `occurred_at` is reformatted to RFC3339Nano. `environment` comes from config, never from the message. `NotificationID` stays unset: the DTO carries the field, the mapping never fills it.
- Attribute names live in `internal/consumers/payments/constants.go`. They are the publisher contract from payment-webhook. Rename one only with the publisher change.

## Drop versus retry

The classification lives in exactly two places: a `mapMessage` error inside `payments.Handle`, and `errors.Is(err, usersclient.ErrInvalidArgument)` beside it. No other layer classifies.

| Case | `Handle` returns | Service mode | Lambda mode |
|---|---|---|---|
| Unmappable message: empty body, missing `event_id` or `event_type`, missing or unparsable `occurred_at` | nil, after a warning log | Deleted as a success | Absent from batch failures, so the mapping deletes it |
| Users answers Connect code `invalid_argument` | nil, after a warning log | Deleted as a success | Absent from batch failures, so the mapping deletes it |
| Every other failure: transport error, read error, oversize response, undecodable success body, any other non-2xx code | The error, unchanged | Left untouched; redelivers after the visibility timeout and redrives to the DLQ after the queue receive budget | Listed in `BatchItemFailures`; the mapping redelivers it |

- A dropped message counts as succeeded everywhere downstream: the processor omits it from the failed list, the batch records `success` unless a real failure occurred, and no failure counter fires for the drop itself.
- Drop deliberately or not at all. A permanently invalid message fails identically on every retry and blocks its FIFO group until the receive budget sends it to the DLQ. That cost is the reason the drop exists.
- Add a new drop class only beside the two existing decision points, only for failures that cannot succeed on retry, and only with a test beside `TestPaymentsHandleDropsUnmappable` and `TestPaymentsHandleDropsUsersInvalidArgument`.

## Delete and redrive semantics

- Service mode: the poller computes the succeeded set as every received message minus the processor's failed ids, then issues one `DeleteBatch` for that set. A delete failure logs a warning and the messages redeliver; the loop continues.
- Lambda mode: `handleBatch` returns only the processor's failed ids as `SQSEventResponse.BatchItemFailures`. The event source mapping deletes the unlisted successes and redelivers the listed failures.
- This service sets no visibility timeout, no receive count, and no redrive policy. Those numbers live on the queue, provisioned by IaC. Use the `iac-infra` skill for queue settings.

## Adding a consumer

1. Add `internal/consumers/<name>/` implementing `contracts.Consumer`, with its own mapping, DTOs, and attribute constants beside it. Call its downstream through a new `internal/platform/<downstream>client/` following the usersclient pattern in [conventions](conventions.md).
2. Register the consumer in `newCore` in `internal/app/boot/wiring.go` under its queue ARN, and add a `Core` field only if service mode must reach it directly.
3. Add its config keys: the queue URL for the dev poller and the queue ARN for Lambda routing. Resolve them in `internal/config/config.go` and default them in `internal/config/constants.go`.
4. Wire its poller in `startPollers`. Today that function hardcodes the single payments poller; a second queue means a second goroutine there, each on the shared cancellable context.
5. Provision the queue and its DLQ through IaC (`iac-infra` skill), and one event source mapping on this service's single Lambda function outside this tree. Provision nothing from this tree.
6. Pin the drop-versus-retry table for the new consumer in `tests/unit/consumers/<name>/`.

[Back to the briefing](../SKILL.md)
