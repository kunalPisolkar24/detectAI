# Data: Postgres truth, the Redis overlay, payment claims, and retention

Use this file for persistence decisions. Postgres holds the truth through versioned migrations and SQL functions. Redis holds disposable copies that any fault may discard.

## Source of truth

- Tables are `users`, `auth_identities`, `sessions`, `payment_customers`, `payment_addresses`, `payment_subscriptions`, `payment_transactions`, `payment_events`, `payment_methods`, and `usage_counters`, created by paired migrations `000001`–`000010` in `database/migrations/`. Boot creates nothing; migrations are applied outside the process. See [running](running.md).
- Identity keys: `users.id` and unique `users.email`; `auth_identities` unique on `(provider, provider_account_id)` and on `(user_id, provider)`; `sessions.id` with indexes on active-by-user, expired, and revoked rows.
- Payment keys are `(environment, id)` composite primary keys on customers, addresses, subscriptions, transactions, and payment methods. `payment_events` is keyed on `event_id` text alone — the dedup key carries no environment. `usage_counters` is keyed on `user_id`.
- Repository code calls the migration SQL functions through generated sqlc (`database/queries/` → `internal/platform/db/sqlc/`). A behaviour change in a function is a new migration plus `make sqlc-generate`, never an edit to generated code. Follow the README expand/contract rule: additive first, destructive in a later release; down files are for local resets.
- `repository.Postgres` embeds the three stores and implements `Transactor.WithTx` over the pool. `WithSavepoint` layers a pgx savepoint on the ambient transaction; the payment apply step runs inside one so a domain refusal can roll back its own writes while the outer transaction records the outcome.

## Payment-event lifecycle

- Statuses are `received`, `orphan`, `failed`, `applied`, `stale`, `ignored`. Ingest inserts `orphan` when the envelope carries no `user_id`, else `received`. `inserted` is true only when the `ON CONFLICT (event_id) DO NOTHING` insert landed a row.
- Ingest validation is stateless only: payload parses, envelope `event_id`/`event_type`/`occurred_at` agree when present, `occurred_at` is not more than 5 minutes in the future, and handled event families carry their required fields (subscription id plus status, transaction id plus status plus currency, customer id, address id plus customer id plus country, payment-method id plus customer id plus type unless deleted). State-dependent rules stay in `ProcessBatch`.
- Claim picks rows in `received`/`orphan`/`failed` with `next_attempt_at <= now()` and no live claim (`claimed_at` null or older than the lease), ordered by `next_attempt_at, occurred_at`, `FOR UPDATE SKIP LOCKED`. The claim commits its own transaction: `attempts + 1` and `claimed_at = now()` survive a crashed processing attempt.
- `ProcessBatch` claims exactly one event per iteration (`ClaimPaymentEvents(ctx, 1, lease)`), processes it in a second transaction, then loops. A claim failure fails the RPC; a processing failure marks the claimed row failed in a fresh transaction and the batch continues. No row is processed twice inside one batch, and ordering comes from the claim order, not the insert order.
- Attempt caps are checked against the already-incremented count at processing start: 5 attempts normally, 50 when `last_error` is an orphan reason (`user not resolved`, `subscription not present yet`). At the cap the row settles `ignored` with `attempts exhausted` and counts `ignored`, never `retried`.
- Retry backoff writes `next_attempt_at`: 5s doubling to a 60s cap normally; 30s doubling to a 30m cap for orphan reasons. `MarkPaymentEventFailed` always settles the row `failed` (orphan is only the ingest-time status), clears the claim, and stores the reason.

## Outcome counters

Each processed event contributes exactly one counter to the `ProcessBatch` response and one `users_payment_events_total{outcome}` increment:

| Outcome | Settled status or path |
|---|---|
| `applied` | Entity upsert committed, then `MarkPaymentEventApplied` in the same transaction |
| `stale` | `occurred_at` at or before the stored row's `last_occurred_at`: row settles `stale`, entity untouched |
| `ignored` | Owner/customer mismatch, invalid subscription transition, unknown event type, or attempts exhausted |
| `retried` | Domain refusal (`ErrNotFound`/`ErrConflict`) or an unexpected processing error: row settles `failed` with backoff |
| `orphaned` | No resolvable user, or a non-active/non-trialing subscription event for a missing subscription: row settles `failed` with an orphan reason |

- User resolution order for non-customer-keyed events: envelope `user_id`, payload custom data, then `payment_customers(environment, customer_id)` → user. `address.*` and `payment_method.*` events are customer-keyed and skip resolution; they may settle with no user to invalidate.
- Subscription transitions are a closed map in `payment_rules.go`: from ``, `trialing`, `active`, `paused`, `past_due`, or `canceled` only the listed targets apply. A missing subscription accepts only `active`/`trialing` targets (or a `.imported` suffix); anything else orphans. `subscription.canceled` and `user.cancel_subscription` derive the `canceled` target without a payload status.
- Amounts convert decimal strings to minor units exactly in the parser; a malformed present amount fails the parse and retries. Money never passes through a float.
- Payment-method enrichment runs after an `applied` outcome, outside the processing transaction: a best-effort Paddle fetch fills only still-empty brand, last4, expiry, PayPal email, address id, or type, and never resurrects a `deleted` method. A failure logs and changes no counter.

## Sweep and cleanup

- `Sweep` lists due subscriptions in one transaction — status `active`/`trialing`/`past_due`, scheduled action null or `cancel`, `current_period_end < sweep_time`, ordered by period end, `FOR UPDATE SKIP LOCKED` — skips any row whose `last_occurred_at` is after `sweep_time`, and cancels the rest with `canceled_at = sweep_time`. The returned `canceled` counts rows the cancel actually changed; distinct owners are cache-invalidated after commit.
- Payment cleanup deletes `applied`/`stale` rows older than `older_than` and `ignored` rows older than the greater of `older_than` and 14 days, oldest first. The scheduler's default `older_than` is 168h, so ignored rows are held the 14-day floor the README promises.
- Session cleanup deletes rows with `expires_at <= now()` or revoked over 7 days ago. Both cleanup RPCs validate `1 <= batch_limit <= 10000` in the service before the SQL clamp applies.
- Retention index supports only the terminal statuses (`applied`, `stale`, `ignored`); the claim index covers the live statuses by `next_attempt_at`.

## Redis overlay

- Cold reads share one skeleton in the cache wrappers: coalesce same-process duplicates with singleflight, consult the negative marker, take the Redis lock, re-read inside the lock, fill from Postgres under `QUERY_TIMEOUT`, then store the copy. Resources: user by id, email→id pointer, session by id (with epoch check), and the owner's subscription list.
- A Postgres `not_found` (or an invalid/revoked/expired session) writes a negative marker. Later lookups answer from the marker until it expires or a write clears it. A marker read fault counts as no marker.
- Writes invalidate after the Postgres write succeeds, best-effort. `LogoutAll` does not delete session copies: it writes a fresh random epoch to `session_epoch:{user_id}` (24h TTL), and cached session envelopes carry the epoch they were filled under. A mismatch is a miss and forces the locked re-read.
- Session revocation always negative-marks the target session after the write, even when the owner-scoped SQL matched no row. A foreign revoke therefore refuses the victim's session for the one-minute marker TTL; the load rig pins this behaviour. Do not "fix" it without updating that rig.
- The Redis lock uses jittered backoff over a bounded attempt count. On exhaustion or lock fault the fill runs unlocked and logs a warning. Lock TTL comes from `LOCK_TTL` and must exceed `QUERY_TIMEOUT` by at least 1s, or boot refuses. See [config](config.md).
- Redis unreachable at boot keeps the real plane on a lazily reconnecting client; only a malformed endpoint fails the boot. Setup never swaps in the null plane — the `Null` store, limiter, and locker serve tests and degraded wiring, not the boot path.
- Deletes run one key per command. A multi-key DEL is rejected by ElastiCache Serverless with CROSSSLOT; single-key deletes work on every topology.
- Rate-limit keys are `users:rate_limit:{identity}:{scope}`, counted per minute, bounded at 250ms, and fail open on fault. A decode failure on a cached value counts as a miss.

## Keys and TTLs

Defined in `internal/platform/cache/keys/`. The Redis store adds up to 15% TTL jitter on write so co-written keys do not expire in one instant.

| Key | Holds | TTL |
|---|---|---|
| `users:user:{id}` | User envelope | 1h |
| `users:email:{sha256-16}` | Email → user id pointer | 1h |
| `users:session:{id}` | Session envelope with epoch | 5m, capped at session expiry |
| `users:session_epoch:{user_id}` | Current session epoch | 24h |
| `users:subscription:{user_id}` | Owner's subscription list | 5m |
| `users:session_touch:{id}` | Activity throttle marker | 6h |
| `users:geo:{ip}` | Geo lookup for a public IP | 24h |
| `users:nf:{resource}` | Negative marker | 1m |

- Lock keys are `users:lock:{resource}`. Flight keys are process-local and never reach Redis.
- Geo caching applies only to public IPs; private, loopback, link-local, and unspecified addresses skip the lookup and the cache entirely.

## Usage counters

- One row per user carries the current `usage_day`, `daily_count`, and `total_count`. A new day resets the daily count in the upsert; the total never resets.
- The consume function refuses the increment when the day's count is already at the limit (limit `<= 0` means unlimited) and returns `allowed=false` without counting. The facade gate checks `remaining` before work and charges after success; both paths fail open on store faults. See [api](api.md) and [observability](observability.md).

[Back to the briefing](../SKILL.md)
