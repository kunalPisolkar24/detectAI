# Payments and Usage

Two payment planes share this service. The **event plane** (api-key only) ingests Paddle-shaped events into `payment_events` and applies them one claim at a time in `ProcessBatch`; reads and subscription control (session required) serve the projected rows and call Paddle for mutations. The **usage plane** gates inference on a daily counter that premium (an entitled subscription) lifts.

## Ingest and processing

`IngestEvent` (api-key only) validates structure before any insert — handler envelope first (`event_id`, `event_type`, `occurred_at`, non-empty `payload`, `environment` ∈ `sandbox|production`, parseable `user_id` when present), then `validateIngestPayload`: `occurred_at` not zero and not more than 5 minutes in the future, payload parses (amounts are decimal strings converted exactly to minor units), payload envelope agrees with the request envelope when present, and per-type required fields (`subscription.*`/`user.cancel_subscription` need a subscription id and status; `transaction.*` needs id/status/currency; `customer.*`, `address.*`, `payment_method.*` analogously). A rejection answers `invalid_argument` and inserts nothing — the caller keeps the message (downstream it lands in `payment_events_dlq.fifo`).

Accepted events are **idempotent on `event_id` alone**: `ON CONFLICT DO NOTHING` answers `inserted:false` for a duplicate and changes nothing. `user_id` present → status `received`; absent → `orphan`.

`ProcessBatch` (`batch_limit` 1–10000, `lease` > 0) claims **one event at a time and commits the claim** (`attempts` incremented, `claimed_at` set) before processing it, so a crash still counts as an attempt and the row frees when the lease expires. The claim query takes `status ∈ (received, orphan, failed)`, `next_attempt_at ≤ now`, lease expired or null, ordered by `next_attempt_at, occurred_at`, `FOR UPDATE SKIP LOCKED` — concurrent batches stay disjoint. Each apply runs in its own savepoint; outcomes are counted per event and recorded to `users_payment_events_total{outcome}`.

| Outcome | Meaning |
|---------|---------|
| `applied` | row upserted, event marked `applied` |
| `stale` | `occurred_at ≤` the row's `last_occurred_at` — event marked `stale`, nothing changes |
| `ignored` | terminal: unknown type, owner/customer mismatch, invalid subscription transition, or attempts exhausted |
| `retried` | marked `failed` with `next_attempt_at` backoff; domain errors (not-found/conflict) land here too |
| `orphaned` | user or subscription not resolvable yet; same backoff machinery, longer cap |

Attempt caps: 5 for ordinary failures, 50 when `last_error` is an orphan reason (`user not resolved`, `subscription not present yet`). Backoff doubles per attempt — 5s→60s ordinary, 30s→30m orphan. User resolution for non-customer-keyed events: envelope `user_id`, else payload `custom_data.user_id`/`userId`, else the `payment_customers` row. `address.*` and `payment_method.*` events are customer-keyed and skip resolution.

Applies dispatch on type prefix: `subscription.*` + `user.cancel_subscription`, `transaction.*`, `customer.*`, `address.*`, `payment_method.*`; anything else is `ignored` (unknown event type). Subscription applies enforce a transition table (empty → trialing/active/paused/past_due/canceled; canceled may re-open to active/trialing) and may only create a missing row from `active`/`trialing`/`*.imported` events — other first sightings orphan-retry. Row upserts are SQL-guarded by `last_occurred_at` (newer, or same event id), so out-of-order applies cannot regress state. After an applied payment-method event missing card brand or PayPal email, the service enriches from Paddle (`GET /customers/{id}/payment-methods/{id}`) filling only empty fields, outside the transaction, best-effort.

`Sweep` (api-key only, `environment` + `sweep_time` + batch 1–10000) cancels due subscriptions in one transaction: status `active|trialing|past_due`, no scheduled action or a scheduled `cancel`, `current_period_end < sweep_time`, `FOR UPDATE SKIP LOCKED`; rows whose `last_occurred_at > sweep_time` are skipped. `Cleanup` (payments) deletes `applied`/`stale` events older than the interval and `ignored` events older than `max(interval, 14 days)`.

```mermaid
graph TB
    START(["start: ProcessBatch call"]) --> CLAIM["claim one event<br/>commit attempts + claimed_at"]
    CLAIM --> NONE{"a claimable event?"}
    NONE -->|"none"| DONE["tallies so far"] --> EBATCH(["end: ProcessBatchResponse counts"])
    NONE -->|"claimed"| CAP{"attempts at cap?<br/>5, or 50 for orphans"}
    CAP -->|"yes"| IGN["mark ignored:<br/>attempts exhausted"] --> TALLY
    CAP -->|"no"| RES{"user resolvable?<br/>(customer-keyed events skip)"}
    RES -->|"no, not subscription"| ORP["mark failed (orphan backoff)"] --> TALLY
    RES -->|"yes / n-a"| APP["apply in savepoint:<br/>subscription · transaction · customer · address · payment_method"]
    APP --> OUT1{"apply outcome?"}
    OUT1 -->|"applied"| MARK["mark applied, enrich method if needed"] --> TALLY
    OUT1 -->|"stale / ignored"| SETST["set terminal status with reason"] --> TALLY
    OUT1 -->|"retry (incomplete / not-yet-present)"| RET["mark failed:<br/>5s-60s or 30s-30m backoff"] --> TALLY
    OUT1 -->|"domain error"| RET
    TALLY["count outcome, record metric,<br/>invalidate user + subscription caches"] --> CLAIM
```

Stuck rows are inspectable and replayable in SQL (events stay in the DB; `ignored` is terminal until cleanup):

```sql
SELECT event_id, event_type, status, attempts, last_error, created_at
FROM payment_events
WHERE status IN ('received', 'orphan', 'failed', 'ignored')
ORDER BY created_at;

UPDATE payment_events
SET status = 'received', attempts = 0, next_attempt_at = now(),
    claimed_at = NULL, last_error = ''
WHERE event_id = '<event_id>';
```

## Reads, entitlement, and mutations

Every payment row is keyed by environment (`sandbox`|`production`). The **current subscription** is the user's latest by `last_occurred_at`, except an entitled one wins over a newer non-entitled row. **Entitled** (premium): environment equals the configured `PADDLE_ENVIRONMENT`, status `active` or `trialing`, no scheduled cancel/pause already effective, and `current_period_end` valid and in the future — a missing period end is never premium.

| RPC | Behavior |
|-----|----------|
| `GetSubscription` | current subscription + billing address; empty response field when the user has none |
| `ListTransactions` | offset paging (default 20, cap 100); default statuses `billed, paid, pending, completed, past_due, canceled, voided` (caller may add `draft`, `ready`); `invoice_contains` is LIKE-escaped, ≤ 100 chars; `environment`/`billed_from`/`billed_to`/`offset < 0` validated |
| `ListPaymentMethods` | methods via the user's `payment_customers` rows; `deleted` filtered in SQL; `environment` optional filter |
| `GetTransactionInvoiceURL` | finds the transaction (given environment, else `production` then `sandbox`); another user's transaction answers `not_found`; invoice available only with invoice number, `total > 0`, status `completed` or `billed` — else `failed_precondition` |
| `CancelSubscription` / `PauseSubscription` / `ResumeSubscription` / `RemoveScheduledChange` | state-machine guards per operation (already-canceled, already-paused-with-same-resume, and no-scheduled-change are idempotent no-ops returning the current view); violations → `failed_precondition` |

Mutations call Paddle, then **merge the Paddle response into the reply only — nothing is written back to Postgres**; the projected row changes when the resulting webhook event is processed. Paddle errors map: 400 → `invalid_argument`, 404/409 → `failed_precondition` (subscription locked), 429/5xx/transport → `unavailable`. With no `PADDLE_API_KEY` the `Null` client answers `unavailable` on every mutation and invoice fetch. Resume allows a 30s floor over `PADDLE_TIMEOUT` because it can charge synchronously.

## Paddle client

Base URLs by environment: `https://api.paddle.com` (production), `https://api.sandbox.paddle.com` (sandbox); bearer auth; JSON bodies capped at 1 MiB on read. Calls: `POST /subscriptions/{id}/cancel|pause|resume`, `PATCH /subscriptions/{id}` (`scheduled_change: null` removes a scheduled change), `GET /transactions/{id}/invoice?disposition=attachment` (expiry from the `Expires` header, else now + 1h), `GET /customers/{id}/payment-methods/{id}`.

## Usage accounting

`usage_counters` holds one row per user: `usage_day` (UTC date), `daily_count`, `total_count`. The gate (`usage.Check`, run by the inference facade) resolves the effective limit first:

- Entitled subscription in `PADDLE_ENVIRONMENT` → premium: limit 0, always allowed, charges still counted with `premium=true`.
- Else the configured `USAGE_DAILY_LIMIT` (default 100; 0 = unlimited) applies.

`Check` refuses only on a definitive exhausted allowance (`remaining = 0` → `resource_exhausted`); any store or resolution failure **fails open**. `Charge` runs after successful inference work (for streams, when the result event arrives) via the atomic `usage_consume` SQL function — insert-or-increment with the limit as a `WHERE` guard, resetting `daily_count` when the stored day rolls over; an over-limit charge writes nothing. `GetUsage` returns the snapshot behind `UserService.GetUsage`: premium reports `daily_limit = 0` and `remaining = -1` (unlimited). Failures in `Charge` are logged and dropped — completed work never fails retroactively.

```mermaid
sequenceDiagram
    autonumber
    participant W as workers / scheduler (api-key only)
    participant H as WorkerHandler
    participant S as PaymentService
    participant M as Postgres
    participant P as Paddle API

    W->>H: IngestEvent (envelope validated)
    H->>S: validate payload structure
    alt structurally invalid
        S-->>H: invalid_argument (nothing inserted)
    else valid
        S->>M: payment_events_create (ON CONFLICT DO NOTHING)
        M-->>S: inserted true/false
        S-->>H: IngestEventResponse{inserted}
    end
    W->>H: ProcessBatch(batch_limit, lease)
    loop one event at a time
        H->>S: claim (own tx) -> apply (savepoint)
        S->>M: payment_events_claim / upserts / mark outcome
        opt payment method missing brand/email
            S->>P: GET payment method (enrich, best-effort)
        end
    end
    S-->>H: ProcessBatchResponse{applied, stale, ignored, retried, orphaned}
    note over S,M: each claim commits before its apply - a crash counts as an attempt and frees at lease expiry
```

## See also

- [Data Model](data-model.md) · [Cache](cache.md) · [Downstream Facades](downstream-facades.md) · [RPC API](../reference/rpc-api.md)
