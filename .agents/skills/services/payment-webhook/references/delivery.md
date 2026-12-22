# Delivery: message shape, dedup, grouping, budget, and fault mapping

Use this file for publish decisions. One accepted delivery becomes one SQS message. The send response is the durability point.

## Message shape

- Send the request body as `MessageBody`, byte-for-byte. Parse metadata for shaping only; never re-encode the body.
- Carry metadata on SQS message attributes. The worker needs no field beyond the body and the attributes defined here.
- Always set `source` to `paddle` and `event_type` to the parsed type. Set `event_type="unknown"` when the parse yields no type.
- Set `event_id`, `occurred_at`, `subscription_id`, `transaction_id`, `customer_id`, and `user_id` only when the parsed value is non-empty. Omit blank attributes. Set every attribute's data type to `String`.
- Attribute names and values live in `internal/platform/queue/constants.go` and `internal/platform/events/`. Treat a rename as a worker-contract change.

## Dedup

- Set `MessageDeduplicationId` to the parsed `event_id` when present.
- Fall back to the lowercase hex SHA-256 of the raw body when the parse yields no event id. The fallback is reachable on live deliveries: a parse-defeating body passes the envelope and queues with no parsed event id. See [validation](validation.md).
- SQS FIFO dedup absorbs immediate duplicate sends that carry the same dedup ID. Add no app-side dedup store.

## Group ladder

Apply the rungs in this order. The first rung with a value wins:

1. `subscription:<subscription_id>`
2. `customer:<customer_id>`
3. The raw `event_type`, unless blank or `unknown`
4. `default`

- Resolve subscription and customer ids through `events.ParseEvent`: explicit field first, then the `sub_` or `ctm_` prefixed `data.id`.
- Treat transaction ids as attributes only. A transaction id never selects a group.
- Expect no ordering across groups. FIFO ordering holds per group. The worker orders cross-entity events by `occurred_at`.

## Publish budget

- Wrap `SendMessage` in a context bounded by `PUBLISH_BUDGET` (default 5s). `queue.Service.Publish` owns the bound.
- Issue one `Publish` call per accepted delivery. Run no app retry loop around it.
- Configure no extra SDK retry options in boot wiring. Make no claim about attempt counts inside the SDK; the budget-bounded context is the only attempt bound this code controls.
- Map budget expiry, caller cancellation, and a context that died during send to `ErrDeadlineExceeded`.
- Answer 200 `{"status":"queued"}` only after `SendMessage` returns success.

## Fault mapping

| Publish outcome | HTTP | Response rule |
|---|---|---|
| Success | 200 | `{"status":"queued"}` |
| `ErrEnqueueUnavailable` | 503 | `queue unavailable`, `retryable:true`, `Retry-After` set |
| `ErrDeadlineExceeded` | 503 | `queue unavailable`, `retryable:true`, `Retry-After` set |
| Any other error | 500 | `unexpected error`, no `Retry-After` |

- Set `Retry-After` to the publish budget rounded up to whole seconds.
- Map SQS API codes `ThrottlingException`, `InternalFailure`, and `ServiceUnavailable` to `ErrEnqueueUnavailable`.
- Map every non-API transport error to `ErrEnqueueUnavailable`. An unreachable queue answers the same 503 as throttling.
- Pass context deadline and cancellation errors through the adapter unmapped. `queue.Service` owns the deadline verdict.
- Pass every other SQS API error through unmapped. The handler answers 500 and logs the error. Never advertise a retry for a fault that cannot succeed on retry.

## Metric status partition

- Record publish status `timeout` only for `ErrDeadlineExceeded`.
- Record `success` on a nil error and `error` for every other failure, including `ErrEnqueueUnavailable`.
- Add no second status value without updating the partition rule: counter sums must never double-count one delivery.

## Adding a fault or attribute: decision checklist

1. Classify the fault as retryable or not. Retryable faults map to 503 with `Retry-After`. Non-retryable faults take the generic 500 path with no retry advertised.
2. Place the mapping at the owning layer. Map a named SQS API code in `SQSAdapter.Publish`. Map a non-API transport error in the adapter. Define the outcome sentinel in `internal/platform/queue/errors.go` (`ErrEnqueueUnavailable` or `ErrDeadlineExceeded`). Pass context deadline and cancellation errors through the adapter unmapped; `queue.Service` maps them to the deadline sentinel.
3. Assign exactly one metric status. Use `timeout` only for `ErrDeadlineExceeded`. Use `error` for `ErrEnqueueUnavailable` and every other failure. Use `success` only on a nil error. Never record two statuses for one delivery.
4. For a new attribute, decide always-set or omit-when-blank. Always-set follows `source` and `event_type`. Omit-when-blank follows the six optional id and time attributes. Add the name to `internal/platform/queue/constants.go`, carry the value as a `String` attribute, and treat a rename as a worker-contract change.

## Boundaries

- Create no queue at runtime. Look up no queue attributes at runtime. `QUEUE_URL` is the only queue parameter the app knows.
- Set no visibility timeout, retention, redrive, or content-based dedup setting in this service. Queue provisioning belongs to IaC. Use the `iac-infra` skill for queue settings.
- Send no second message for one delivery. Fan-out belongs to the worker.

[Back to the briefing](../SKILL.md)
