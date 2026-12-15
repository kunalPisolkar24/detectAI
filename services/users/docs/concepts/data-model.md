# Data Model

Postgres (pgxpool, `DATABASE_URL`) is the only store. The schema is ten paired golang-migrate files in `database/migrations/` (`000001`–`000010`, sequential); each up file creates its table **and the SQL functions** that read/write it. `database/queries/*.sql` wraps those functions for sqlc (generated code in `internal/platform/db/sqlc/`, engine `pgx/v5`, uuid → `uuid.UUID`), and `internal/repository/` adapts rows to the domain models in `internal/models/`, mapping pg errors to the sentinel vocabulary (`ErrNotFound`, `ErrConflict`/`ErrEmailTaken`, `ErrUnavailable` for timeouts/retryable errors).

How migrations run: **never at boot.** Locally `make migrate-up` (host CLI from `make migrate-install`, pinned v4.20.1) or `make migrate-up-image` (the built image's `/app/migrate -path /migrations -database "$DATABASE_URL" up` — the image ships the binary and the SQL). Prod rule from the service history: expand/contract only — additive first, code tolerates old and new during rollout, destructive changes in a later release; down files are for local/staging resets, not prod rollback. Create one with `make migrate-create name=add_x`.

## Tables

| Table | Primary key | Key columns besides PK | Indexes / constraints |
|-------|-------------|------------------------|-----------------------|
| `users` | `id` uuid | `email` (lowercased by CHECK), name/first/last/image, `email_verified_at` | `UNIQUE (email)` |
| `auth_identities` | `id` uuid | `user_id` FK→users CASCADE, `provider` ∈ google/github/credential, `provider_account_id`, `provider_email`, `password_hash` | `UNIQUE (provider, provider_account_id)`, `UNIQUE (user_id, provider)`, credential rows must carry a hash |
| `sessions` | `id` uuid | `user_id` FK→users CASCADE, `expires_at`, `revoked_at`, client snapshot (`ip_address inet`, UA/browser/os/device_type/country/city), `last_seen_at` | partial: active by `(user_id, last_seen_at DESC)`, expired by `expires_at`, revoked by `revoked_at` |
| `payment_customers` | `(environment, customer_id)` | `user_id` FK→users RESTRICT, email, status, `last_event_id`, `last_occurred_at` | `UNIQUE` per env; index `(user_id, environment)` |
| `payment_addresses` | `(environment, address_id)` | `customer_id`, `country_code`, address lines, status, last-event stamps | no FK to customers (text id) |
| `payment_subscriptions` | `(environment, subscription_id)` | `user_id` FK RESTRICT, customer/address ids, `status`, price/currency, scheduled action/effective/resume, period bounds, `next_billed_at`, canceled/paused/started stamps | `(user_id, last_occurred_at DESC)`, sweep index `(environment, status, current_period_end)` |
| `payment_transactions` | `(environment, transaction_id)` | `user_id` FK RESTRICT (nullable), subscription/customer/address ids, `status`, origin, invoice number, currency, minor-unit amounts (bigint), `billed_at` | `(user_id, billed_at DESC NULLS LAST, transaction_id DESC)` |
| `payment_methods` | `(environment, payment_method_id)` | `customer_id`, `address_id`, `type`, brand/last4/expiry, PayPal email, origin, `status` (default `active`), `saved_at` | `(environment, customer_id, saved_at DESC NULLS LAST)` |
| `payment_events` | `event_id` text | `environment`, `event_type`, `occurred_at`, `notification_id`, `source` (default `paddle`), nullable `user_id` FK SET NULL + customer/subscription/transaction ids, `payload jsonb`, `status` ∈ received/orphan/failed/applied/stale/ignored, `attempts`, `next_attempt_at`, `claimed_at`, `last_error`, `applied_at` | sweep partial `(status, next_attempt_at)`; retention partial `(created_at)` |
| `usage_counters` | `user_id` uuid FK→users CASCADE | `usage_day` date, `daily_count`, `total_count` | PK only; `usage_consume` is the atomic guard |

Every payment row carries `last_event_id` + `last_occurred_at`; upserts only apply when the incoming `occurred_at` is newer (or the same event replays) — the stale guard that makes out-of-order webhook delivery safe. Relationships between payment tables are **text ids without foreign keys** (only `user_id` has an FK): ownership checks happen in the service layer ([Payments and Usage](payments-and-usage.md)).

## SQL function layer

Migrations define the data access as plpgsql/sql functions; queries call them. The load-bearing ones:

| Function (migration) | Role |
|----------------------|------|
| `register_user`, `register_oauth_user` (000003) | one-transaction user + identity + session |
| `sessions_create` (000003) | insert session; pre-deletes the user's expired / long-revoked rows |
| `sessions_touch` (000003) | sliding expiry capped at `created_at + max_age`, only for live rows |
| `sessions_cleanup_expired` (000003) | batched delete, `FOR UPDATE SKIP LOCKED`, limit clamped 1–10000 |
| `payment_events_create` (000008) | insert `ON CONFLICT (event_id) DO NOTHING` → boolean inserted |
| `payment_events_claim` (000008) | pick claimable rows `FOR UPDATE SKIP LOCKED`, commit `attempts+1`/`claimed_at` |
| `payment_events_cleanup` (000008) | applied/stale past interval; ignored past `max(interval, 14d)` |
| `payment_subscriptions_due` + `_sweep_cancel` (000006) | sweep selection (locked in the caller's tx) and guarded cancel |
| `usage_consume` / `usage_get` (000009) | atomic daily increment under the limit guard; read snapshot with `remaining` (`-1` = unlimited) |
| `payment_*_upsert` (000004–000007, 000010) | env-scoped upserts guarded by `last_occurred_at` |

Repository transactions: `repository.Postgres.WithTx` runs a function in one pgx transaction over scoped stores; `WithSavepoint` nests a savepoint (payment applies roll back independently of the batch claim). `pgutil.Wrap` translates `23505` → conflict sentinel, `23503` → not-found sentinel, `pgx.ErrNoRows` → not-found, timeouts/retryable/canceled → `ErrUnavailable`.

## Relationships

```mermaid
classDiagram
    class users {
        id uuid PK
        email unique
    }
    class auth_identities {
        id PK
        user_id FK
        provider
        provider_account_id
    }
    class sessions {
        id PK
        user_id FK
        expires_at
        revoked_at
    }
    class payment_customers {
        (environment, customer_id) PK
        user_id FK RESTRICT
    }
    class payment_addresses {
        (environment, address_id) PK
        customer_id text
    }
    class payment_subscriptions {
        (environment, subscription_id) PK
        user_id FK RESTRICT
        customer_id text
        address_id text
    }
    class payment_transactions {
        (environment, transaction_id) PK
        user_id FK RESTRICT nullable
    }
    class payment_methods {
        (environment, payment_method_id) PK
        customer_id text
    }
    class payment_events {
        event_id PK
        user_id FK SET NULL nullable
        status
        payload jsonb
    }
    class usage_counters {
        user_id PK FK CASCADE
        usage_day
        daily_count
    }
    users "1" --> "*" auth_identities : CASCADE delete
    users "1" --> "*" sessions : CASCADE delete
    users "1" --> "*" payment_customers : RESTRICT
    users "1" --> "*" payment_subscriptions : RESTRICT
    users "1" --> "*" payment_transactions : RESTRICT nullable
    users "1" --> "0..1" usage_counters : CASCADE delete
    users "1" --> "*" payment_events : SET NULL on delete
    payment_customers "1" --> "*" payment_methods : customer_id text, no FK
    payment_customers "1" --> "*" payment_addresses : customer_id text, no FK
    payment_subscriptions "1" --> "*" payment_transactions : subscription_id text, no FK
    payment_events "1" --> "*" payment_subscriptions : applied via last_event_id guard
    note for users "email stored lowercased (CHECK) - login/OAuth normalize the same way"
    note for sessions "device_type CHECK desktop/mobile/tablet/bot/unknown - the device parser's vocabulary"
    note for payment_events "the ingest inbox: received/orphan/failed are claimable, applied/stale/ignored terminal"
    note for payment_subscriptions "premium is derived, never stored - status + period_end + scheduled action, in PADDLE_ENVIRONMENT"
```

## sqlc workflow

Schema = `database/migrations/` (all up files); queries = `database/queries/*.sql` (one file per table, `-- name:` comments double as the datastore metric operation labels). Regenerate with `make sqlc-generate` (pinned sqlc v1.31.1 via `make sqlc-install`) — never hand-edit `internal/platform/db/sqlc/`. New schema goes through `make migrate-create`, then `make migrate-up` locally, then regenerate.

## See also

- [Payments and Usage](payments-and-usage.md) · [Cache](cache.md) · [Testing](../guides/testing.md)
