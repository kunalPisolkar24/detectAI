# Consumers and Mapping

Registry → poller/processor → one consumer → one users call per message. Drop-vs-retry is decided in the payments consumer, nowhere else. Wire shapes: [Queue and Users Contract](../reference/queue-and-users-contract.md).

## Inventory

One consumer today:

| Queue message | Consumer (`Name()`) | Downstream call | Attempts |
|---|---|---|---|
| `payment_events.fifo` | `payments` | `users.v1.PaymentWorkerService/IngestEvent` | exactly 1 per message; `inserted` verdict discarded |

The handler is `internal/consumers/payments.Payments`; it faces `contracts.Message` (normalized: `ID`, `SourceARN`, `Body`, `Attributes`) and a `*usersclient.Client`. Transport types (SQS, Lambda event) never cross into consumers.

## Registry

`consumers.Registry` maps queue ARN → `contracts.Consumer`. `NewRegistry` copies the map and silently skips blank ARNs and nil consumers. Lookup happens only in Lambda mode, on `Records[0].EventSourceARN` — the whole batch is assumed to come from one queue.

- Registered: `cfg.PaymentsQueueARN` → payments (Lambda only; the dev poller binds the consumer directly and never consults the registry).
- Unknown ARN → the handler logs `lambda: no consumer registered for queue` and returns **every** record as a partial batch failure (nil error): the mapping redelivers all of them. An unset `PAYMENTS_QUEUE_ARN` makes every Lambda batch take this path.

## Poller → processor (service mode)

`queue.Poller.Run` loops until its context is cancelled:

1. `Receive(ctx, batchSize, wait)` — `ReceiveMessage` with `MaxNumberOfMessages=POLL_BATCH_SIZE`, `WaitTimeSeconds=int(POLL_WAIT seconds)`, `MessageAttributeNames=["All"]`. String attribute values only enter the normalized message.
2. Receive error (context alive) → warn log, sleep the 2 s backoff (`pollBackoff`), retry. Receive success with 0 messages → loop immediately (the long-poll already waited).
3. `process`: `TrackJob` span → `processor.Process` → record job/failure metrics → `batch completed` info log → delete the successes with one `DeleteMessageBatch`. A delete error only warns — those messages redeliver and ingest again as duplicates (users dedups by `event_id`).

`processor.Process` is the shared batch engine (both modes): sequential, in delivery order; each message gets a child context with `INGEST_TIMEOUT` when the timeout is positive; a `Handle` error appends the message id to the failed list and the batch continues. No parallelism — sequential order is the per-group FIFO mechanism.

## Mapping — one message to one ingest request

`payments.mapMessage` (`internal/consumers/payments/mapping.go`). Attributes win over the body envelope; the body parse error is ignored (`_ = json.Unmarshal`), so an unparseable body contributes no fallback fields.

| Ingest field | Source | Rule |
|---|---|---|
| `eventId` | attribute `event_id`, else body `event_id` | required — missing → unmappable |
| `eventType` | attribute `event_type`, else body `event_type` | required — missing → unmappable |
| `occurredAt` | attribute `occurred_at`, else body `occurred_at` | required, RFC3339Nano; re-emitted RFC3339Nano — missing/invalid → unmappable |
| `environment` | `cfg.PaddleEnvironment` | `sandbox` default or `production` |
| `source` | attribute `source` | trimmed; omitted when blank |
| `userId` | attribute `user_id` | kept only if it parses as a UUID; non-UUID → omitted (warn log with `event_id`), never a drop |
| `customerId` / `subscriptionId` / `transactionId` | attributes `customer_id` / `subscription_id` / `transaction_id` | trimmed; omitted when blank |
| `payload` | the raw message body, verbatim | marshals as base64 in JSON (Go `[]byte`) |
| `notificationId` | — | never set by the mapping (DTO field exists, `omitempty`) |

Attribute values are trimmed before use. Empty body → unmappable before any fallback.

## Drop-vs-retry

The whole contract lives in `payments.Handle`:

| Outcome | `Handle` returns | Effect (service) | Effect (Lambda) |
|---------|------------------|------------------|-----------------|
| Unmappable message (empty body, missing `event_id`/`event_type`/`occurred_at`, bad timestamp) | `nil` (warn: `message_id` + reason) | deleted with the successes | not returned as failure → deleted by mapping |
| Users rejects `invalid_argument` | `nil` (warn: `message_id` + `event_id`) | deleted | deleted by mapping |
| Ingest succeeds (either `inserted` verdict) | `nil` | deleted | deleted by mapping |
| Any other users error (5xx, transport, decode, oversize) | the error | stays queued; reappears after visibility timeout; DLQ after the queue's receive budget | id returned in `BatchItemFailures`; redelivered by the mapping |

Why drop `invalid_argument`: the same request is rejected identically on every retry, so redelivery would block its FIFO group until the receive budget sends it to the DLQ. Every other failure is assumed transient — the queue is the retry loop. There is no app-side retry.

## Decision flow

```mermaid
graph TB
    START(["start: one message reaches payments.Handle"]) --> MAP{"mappable?<br/>body, event_id, event_type,<br/>occurred_at RFC3339Nano"}
    MAP -->|"no"| DROP1["drop: log warn (message_id),<br/>return nil — acked forever"]
    MAP -->|"yes"| CALL["usersclient.IngestEvent —<br/>one attempt, x-api-key"]
    CALL -->|"success"| ACK["return nil —<br/>inserted verdict discarded"]
    CALL -->|"invalid_argument"| DROP2["drop: log warn<br/>(message_id, event_id), return nil"]
    CALL -->|"any other error"| FAIL["return the error —<br/>message stays queued"]
    DROP1 --> END(["end: acked"])
    DROP2 --> END
    ACK --> END
    FAIL --> END(["end: redeliver"])
```

## One batch, both modes

```mermaid
sequenceDiagram
    autonumber
    participant Q as SQS queue
    participant P as poller (service) / Lambda handler
    participant R as processor
    participant C as payments consumer
    participant U as users IngestEvent

    alt service mode
        P->>Q: ReceiveMessage (long-poll, All attributes)
        Q-->>P: messages
    else Lambda mode
        Note over P,Q: event source mapping delivers the batch (Records[0] ARN routes)
    end
    P->>R: Process(consumer, msgs, INGEST_TIMEOUT)
    loop each message, in order
        R->>C: Handle(msgCtx, msg)
        C->>C: mapMessage - attributes win, body fallback
        alt unmappable
            C-->>R: nil (drop)
        else mappable
            C->>U: IngestEvent (one attempt)
            alt success or invalid_argument
                U-->>C: inserted / invalid_argument
                C-->>R: nil (ack, or drop)
            else other error
                U-->>C: error
                C-->>R: error (retry)
            end
        end
    end
    R-->>P: failed message ids
    alt service mode
        P->>Q: DeleteMessageBatch (successes only)
    else Lambda mode
        P-->>Q: BatchItemFailures = failed ids (mapping deletes the rest)
    end
```

## Where a new consumer goes

1. Add `internal/consumers/<name>/` implementing `contracts.Consumer` (`Name()`, `Handle(ctx, Message) error`), calling its downstream service.
2. Register it in `internal/app/boot/wiring.go` under its queue ARN, and add its config keys (queue URL for the dev poller, queue ARN for Lambda).
3. Provision its queue + DLQ in IaC (`iac/infra`, module `queues`); in prod it rides this service's single Lambda function via one more event source mapping — never a new function per queue.

## The types

```mermaid
classDiagram
    class Consumer {
        <<interface>>
        +Name() string
        +Handle(ctx, msg) error
    }
    class Message {
        +ID: string
        +SourceARN: string
        +Body: []byte
        +Attributes: map~string,string~
    }
    class Payments {
        -client
        -environment: string
        +Name()
        +Handle(ctx, msg)
    }
    class IngestRequest {
        +EventID: string
        +Environment: string
        +EventType: string
        +OccurredAt: string
        +Payload: []byte
    }
    class Client {
        -baseURL: string
        -apiKey: string
        +IngestEvent(ctx, request) bool
        +Post(ctx, path, body)
    }
    class Registry {
        -byARN: map
        +Lookup(arn)
    }
    Consumer <|.. Payments
    Payments o--> Client : the one outbound seam
    Payments ..> IngestRequest : mapMessage builds it
    Registry o--> Consumer
    note for Message "normalized at the transport edge - poller maps SQS fields, the Lambda handler maps event records"
    note for Payments "mapping failures and users invalid_argument collapse to nil here - the only drop decision in the service"
    note for Client "inserted is decoded and returned - Payments discards it, so duplicates ack"
```
