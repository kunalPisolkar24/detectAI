# Queue and Users Contract

Wire contract both sides. Inbound: one SQS message. Outbound: one `IngestEvent` call. Handling rules: [Consumers and Mapping](../concepts/consumers-and-mapping.md). Provisioning: [Infrastructure](../guides/infrastructure.md).

## Queues

| Resource | Name | Shape |
|----------|------|-------|
| Main queue | `payment_events.fifo` | FIFO, visibility timeout 300 s, retention 14 days, content-based dedup off (producers set the dedup id) |
| Dead-letter queue | `payment_events_dlq.fifo` | FIFO, retention 14 days |
| Redrive | `maxReceiveCount = 5` | main → DLQ after 5 receives |

IaC-owned (`iac/infra/terraform/modules/queues`, declared in `orbit.yaml`); the app knows only `PAYMENTS_QUEUE_URL` + `PAYMENTS_QUEUE_ARN`. The local ElasticMQ twin (`iac/infra/docker/elasticmq`, :9324) mirrors this shape in-memory.

Only successful messages are ever deleted by this service: the poller deletes successes after processing; Lambda returns failures to the mapping. Failed messages reappear after the 300 s visibility timeout and redrive to the DLQ after 5 receives.

```mermaid
graph LR
    START(["start: the worker receives a message"]) --> HANDLE{"payments.Handle?"}
    HANDLE -->|"nil (success or deliberate drop)"| DEL["deleted — service: DeleteMessageBatch,<br/>Lambda: not returned as failure"]
    HANDLE -->|"error"| RETRY{"receive budget<br/>left?"}
    RETRY -->|"yes"| VIS["left queued — redelivers<br/>after the visibility timeout"] --> HANDLE
    RETRY -->|"no"| DLQ[("payment_events_dlq.fifo")]
    DEL --> END(["end: delivered"])
    DLQ --> REPLAY["operator replays<br/>from the DLQ (console/CLI)"] --> END
```

## Inbound message

Both transports normalize into `contracts.Message` (`ID`, `SourceARN`, `Body`, `Attributes`):

- Service mode: `ReceiveMessage` with `MessageAttributeNames=["All"]`; only `StringValue` attributes are read.
- Lambda mode: `events.SQSEvent` records; `MessageId`, `Body`, `MessageAttributes[].StringValue`; the batch routes on `Records[0].EventSourceARN`.

All attributes are `String`, trimmed before use:

| Attribute | Required | Used as |
|-----------|----------|---------|
| `event_id` | yes (or body fallback) | `eventId` |
| `event_type` | yes (or body fallback) | `eventType` |
| `occurred_at` | yes (or body fallback) | `occurredAt`, RFC3339Nano |
| `source` | no | `source` |
| `user_id` | no | `userId` — only if a valid UUID, else omitted |
| `customer_id` | no | `customerId` |
| `subscription_id` | no | `subscriptionId` |
| `transaction_id` | no | `transactionId` |

Body fallback (`payloadEnvelope`, parse errors ignored): top-level `event_id`, `event_type`, `occurred_at` strings. The body itself crosses to users **verbatim** as `payload`.

## Outbound: `PaymentWorkerService.IngestEvent`

One call per mappable message — no batching, no retries. Connect JSON over HTTP:

```text
POST {USERS_BASE_URL}/users.v1.PaymentWorkerService/IngestEvent
Content-Type: application/json
Connect-Protocol-Version: 1
x-api-key: {USERS_API_KEY}
```

| JSON field | Value | Notes |
|------------|-------|-------|
| `eventId` | attribute or body `event_id` | required |
| `environment` | `PADDLE_ENVIRONMENT` | `sandbox` (default) or `production` |
| `eventType` | attribute or body `event_type` | required |
| `occurredAt` | parsed RFC3339Nano, re-emitted RFC3339Nano | the proto field is a `Timestamp`; Connect JSON accepts the RFC3339 string |
| `notificationId` | — | never set by the mapping |
| `source` | attribute `source` | omitted when blank |
| `userId` | attribute `user_id` | omitted when blank or non-UUID |
| `customerId` | attribute `customer_id` | omitted when blank |
| `subscriptionId` | attribute `subscription_id` | omitted when blank |
| `transactionId` | attribute `transaction_id` | omitted when blank |
| `payload` | raw message body bytes | base64 in JSON (Go `[]byte`) |

Response: `{"inserted": bool}` — decoded and **discarded** by the consumer (a duplicate still acks). The client reuses connections (`MaxIdleConnsPerHost=4`, no client-side timeout; the per-message `INGEST_TIMEOUT` context bounds the call) and caps the response at 1 MiB.

## Error contract

| Users outcome | Client verdict | Consumer verdict | Message fate |
|---------------|---------------|------------------|--------------|
| 2xx (`inserted` true or false) | `ok` downstream code | nil | acked |
| Non-2xx with Connect `code: "invalid_argument"` | `ErrInvalidArgument` (sentinel via `Error.Is`) | nil — deliberate drop | acked, never redelivered |
| Non-2xx, any other code or unparseable body | `*usersclient.Error` (code parsed from `code`, else `error`) | error propagates | stays queued → redelivery → DLQ after budget |
| Transport/read failure | wrapped error, code `unavailable` | error propagates | stays queued |
| Encode/build failure, response > 1 MiB, decode failure | wrapped error, code `internal` | error propagates | stays queued |

Error detail in logs is truncated to 256 bytes. Unmappable messages never reach this table — they drop in the consumer ([Consumers and Mapping](../concepts/consumers-and-mapping.md)).

## Shapes

```mermaid
classDiagram
    class Message {
        +ID: string
        +SourceARN: string
        +Body: []byte
        +Attributes: map~string,string~
    }
    class payloadEnvelope {
        +EventID: string
        +EventType: string
        +OccurredAt: string
    }
    class IngestRequest {
        +eventId: string
        +environment: string
        +eventType: string
        +occurredAt: string
        +notificationId: string
        +source: string
        +userId: string
        +customerId: string
        +subscriptionId: string
        +transactionId: string
        +payload: []byte
    }
    class ingestResponse {
        +inserted: bool
    }
    Message ..> payloadEnvelope : body fallback when attributes are absent
    Message ..> IngestRequest : mapMessage - attributes win, body verbatim as payload
    IngestRequest ..> ingestResponse : one POST, verdict decoded then discarded
    note for payloadEnvelope "the fallback id/timestamp source - an unparseable body contributes nothing"
    note for IngestRequest "notificationId exists on the wire shape but the mapping never sets it"
    note for ingestResponse "inserted=false is a duplicate - acked exactly like a fresh insert"
```
