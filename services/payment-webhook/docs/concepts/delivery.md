# Delivery

What a verified body becomes on SQS: message shape, ordering, dedup, DLQ. Wire side: [Validation](validation.md). Deployment: [Architecture](architecture.md).

## Why SQS FIFO

| Option | Verdict |
|--------|---------|
| **SQS FIFO** | chosen — one consumer; native ordering + dedup; DLQ via redrive |
| SQS Standard | loses the delivery-order guarantee the worker relies on |
| SNS · EventBridge | nothing to fan out to, no rules to route |
| RabbitMQ (Amazon MQ) · Kafka | cluster ops for a fan-in to one consumer |

`SendMessage` returning 200 is the durability point.

## Queues (IaC-owned)

Provisioned in `iac/infra/terraform` (module `queues`); the app knows only `QUEUE_URL`.

| Resource | Name | Detail |
|----------|------|--------|
| Main queue | `payment_events.fifo` | FIFO, visibility timeout 300 s, retention 14 days, content-based dedup off (app always sets the dedup id) |
| Dead-letter queue | `payment_events_dlq.fifo` | FIFO, retention 14 days |
| Redrive | `maxReceiveCount = 5` | main → DLQ after 5 receives |

Local runs point `QUEUE_URL` at the ElasticMQ emulator (`iac/infra/docker/elasticmq`), which mirrors this shape. Queue creation, redrive, and alarms are never runtime state.

## Message shape

Body crosses **verbatim** — the received bytes, unchanged. Metadata rides `MessageAttributes` (all `String`):

| SQS field | Value |
|-----------|-------|
| `MessageBody` | received bytes, verbatim |
| `MessageDeduplicationId` | `event_id` (SQS dedup window: 5 min) |
| `MessageGroupId` | group-key ladder below |
| `source` | `paddle` (constant) |
| `event_type` | body's `event_type`; `unknown` if blank/unparseable |
| `event_id`, `occurred_at` | envelope-guaranteed; `occurred_at` is the raw RFC3339 string |
| `subscription_id`, `transaction_id`, `customer_id` | explicit field, else `data.id` when it carries the `sub_`/`txn_`/`ctm_` prefix |
| `user_id` | `data.custom_data.user_id` |

Blank optional ids omit their attribute. `Shape` falls back to sha256(body) as dedup id when `event_id` is empty — unreachable through the HTTP handler (the envelope gate requires `event_id`), exercised only by unit fakes. The service never dedups itself; Paddle retries inside 5 min collapse at SQS, later retries reach the worker's idempotency layer.

### Shape types

`Shape`/`GroupKey` are stateless package functions over one parsed `Event` and one outbound `Message`.

```mermaid
classDiagram
    class Message {
        +Body: []byte
        +Source: string
        +EventID: string
        +EventType: string
        +OccurredAt: string
        +SubscriptionID: string
        +TransactionID: string
        +CustomerID: string
        +UserID: string
        +DedupID: string
        +GroupID: string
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
    note for Message "the contract between shaping and transport - no SDK type crosses it, Source is always paddle, the body crosses verbatim"
    note for Event "ParseEvent fills it in one pass over the body - envelope gate and shaping read the same parse, so they can never disagree about an id"
    note for Message "DedupID is EventID when present, else the sha256 of the body - GroupID is the ladder's result"
    Event ..> Message : Shape fills one message from one parse
```

## Group-key ladder

Per-entity ordering domains, one resolution order:

```mermaid
graph LR
    START(["start: shape a message"]) --> S{"subscription id<br/>resolved?"}
    S -->|"yes — data.subscription_id<br/>or sub_-prefixed data.id"| GSUB["subscription:<id>"]
    S -->|"no"| C{"customer id<br/>resolved?"}
    C -->|"yes — data.customer_id<br/>or ctm_-prefixed data.id"| GCTM["customer:<id>"]
    C -->|"no"| T{"event_type known?"}
    T -->|"yes"| GTYPE["event_type — e.g.<br/>transaction.completed"]
    T -->|"no"| GDEF["default"]
    GSUB --> END(["end: one group id"])
    GCTM --> END
    GTYPE --> END
    GDEF --> END
```

- Same-entity events share a group and serialize in FIFO order.
- A checkout burst spans groups deliberately: its events share no single id field, so no group id spans it. The worker rebuilds cross-entity order from `occurred_at`; both keys ship as attributes.

## One publish

Handler → `queue.Service` (shapes, applies the budget) → `Queue` seam → `SQSAdapter` → SQS.

```mermaid
classDiagram
    class Service {
        -queue: Queue
        -budget: Duration
        +Publish(ctx, body)
        +Budget()
    }
    class Queue {
        <<interface>>
        +Publish(ctx, message)
    }
    class SQSAdapter {
        -client
        -url: string
        +Publish(ctx, message)
    }
    class SQSClient {
        <<interface>>
        +SendMessage(ctx, params)
    }
    Queue <|.. SQSAdapter
    SQSAdapter o--> SQSClient
    note for Service "Publish shapes, wraps the one send in the budget context, then maps a crossed deadline or a cancel to ErrDeadlineExceeded"
    note for SQSAdapter "ThrottlingException, InternalFailure, ServiceUnavailable, and every transport outage map to ErrEnqueueUnavailable - dead contexts and a crossed deadline pass through for Service to classify"
    note for SQSClient "no SDK-wide interface exists, so the client satisfies this structurally - the unit fakes inject here"
    note for Queue "one fake in the unit matrix - the adapter is its only real realization"
```

Fault mapping in `SQSAdapter.Publish`: `ThrottlingException` / `InternalFailure` / `ServiceUnavailable` and non-API transport errors → `ErrEnqueueUnavailable` (503 + `Retry-After`). Other API errors pass through unmapped and the handler answers 500 — a code that can never succeed must not advertise a retry.

```mermaid
sequenceDiagram
    autonumber
    participant H as the paddle handler
    participant S as queue.Service
    participant A as SQSAdapter
    participant Q as SQS

    H->>S: Publish(ctx, body)
    S->>S: Shape - body verbatim, one ParseEvent, the ladder run
    S->>S: budget context around the one send
    S->>A: Publish(budgetCtx, message)
    A->>Q: SendMessage - dedup id, group id, attributes
    alt SQS accepts
        Q-->>A: accepted - the durability point
        A-->>S: nil
        S-->>H: nil
        note over H,S: 200 queued
    else SQS throttles or faults
        A-->>S: ErrEnqueueUnavailable
        S-->>H: ErrEnqueueUnavailable
        note over H,S: 503 with Retry-After at the budget's ceil
    else the budget expires first
        S-->>S: the deadline verdict wins - ErrDeadlineExceeded
        S-->>H: ErrDeadlineExceeded
        note over H,Q: if SQS did accept before the deadline, the dedup window collapses the ambiguity to nothing
    end
```

## Dead-letter fate

After 5 receives without the consumer deleting the message, SQS moves it to `payment_events_dlq.fifo` (14-day retention). This service emits no DLQ metrics — depth/age are queue-level (CloudWatch, IaC); no DLQ alarm is provisioned in `iac/` today, so treat DLQ depth as an operator check. Replay: move messages back from the DLQ via console/CLI.

```mermaid
graph LR
    START(["start: the worker receives a message"]) --> OK{"handler succeeds?"}
    OK -->|"yes"| DEL["message deleted"] --> END(["end: delivered"])
    OK -->|"no"| RETRY{"attempt 5<br/>already reached?"}
    RETRY -->|"no"| VIS["message reappears<br/>after the 300 s visibility timeout"] --> OK
    RETRY -->|"yes"| DLQ[("payment_events_dlq.fifo")]
    DLQ --> REPLAY["operator replays<br/>from the DLQ (console/CLI)"] --> END
```

## Downstream consumer

This service's contract ends at `SendMessage`. The consumer is `services/workers` (payments consumer polls `payment_events.fifo`; see its README) — polling, handlers, and idempotency live there, not here.

## Next

- **[Configuration](../getting-started/configuration.md)** — `QUEUE_URL` and emulator bootstrap keys
- **[Observability](observability.md)** — what this service emits (queue-side numbers are CloudWatch/IaC)
