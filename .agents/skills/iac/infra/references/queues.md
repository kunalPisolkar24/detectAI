# Queues: SQS FIFO fabric

Use this file for `queues` ledger entries, `modules/queues`, and the ElasticMQ twin.

## Terraform contract

`aws_sqs_queue`, split at plan time into `terminal_queues` and `redrive_sources`. A redriving queue cannot read its DLQ's ARN from its own block, so `terminal_key_by_name` resolves the target for `aws_sqs_queue.redrive_source`.

| Contract | Value |
|---|---|
| Type | FIFO, `content_based_deduplication = false` |
| Dedup | off — producers send an explicit `MessageDeduplicationId` |
| Visibility | 300s per receive (`visibility_timeout_seconds`, root variable) |
| Retention | 1209600s (14 days, IaC-only; `message_retention_seconds`) |
| Redrive | `max_receive_count` from the ledger (1–1000); target must be terminal, in the same ledger |
| Forbidden | DLQ chains, self-redrive |

Outputs: `queue_urls`, `queue_arns`, `fabric`, `redrive_targets` — all keyed by ledger key.

Production ledger (orbit.yaml `queue` component): `payment_events.fifo` redrives to `payment_events_dlq.fifo` after 5 receives; the DLQ queue itself is terminal (`dlq: ""`).

## Plane notes

No credentials needed. Floci serves SQS at the emulator endpoint; AWS uses region defaults. No plane-specific values exist for this fabric.

## Docker twin

`docker/elasticmq/` — port 9324 (UI 3001), in-memory, down/up drops every held message. Gaps vs. the contract: content-based dedup stays **on**, no retention is set. See [docker-twins](docker-twins.md).

## Consumers

| Env key | Consumer |
|---|---|
| `QUEUE_URL` | payment-webhook |
| `PAYMENTS_QUEUE_URL` | workers |

## Test

`terraform/tests/queues.tftest.hcl` asserts FIFO with dedup off, 300s visibility, 14-day retention, one 5-attempt terminal redrive, and that an empty ledger plans nothing.
