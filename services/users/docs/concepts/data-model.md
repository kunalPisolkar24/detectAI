# Data Model

Postgres (pgxpool, `DATABASE_URL`) is the only store. The schema is ten paired golang-migrate files in `database/migrations/` (`000001`–`000010`, sequential); each up file creates its table **and the SQL functions** that read/write it. `database/queries/*.sql` wraps those functions for sqlc (generated code in `internal/platform/db/sqlc/`, engine `pgx/v5`, uuid → `uuid.UUID`), and `internal/repository/` adapts rows to the domain models in `internal/models/`, mapping pg errors to the sentinel vocabulary (`ErrNotFound`, `ErrConflict`/`ErrEmailTaken`, `ErrUnavailable` for timeouts/retryable errors).

How migrations run: **never at boot.** Locally `make migrate-up` (host CLI from `make migrate-install`, pinned v4.20.1) or `make migrate-up-image` (the built image's `/app/migrate -path /migrations -database "$DATABASE_URL" up` — the image ships the binary and the SQL). Prod rule from the service history: expand/contract only — additive first, code tolerates old and new during rollout, destructive changes in a later release; down files are for local/staging resets, not prod rollback. Create one with `make migrate-create name=add_x`.

## Relationships

Each table is shown in full in its first diagram; where a table reappears in a later diagram it carries only its keys and link columns.

### Identity, sessions and usage

```mermaid
erDiagram
    users ||--o{ auth_identities : "CASCADE on delete"
    users ||--o{ sessions : "CASCADE on delete"
    users ||--o| usage_counters : "CASCADE on delete"

    users {
        uuid id PK
        text email UK "lowercased"
        text name
        text first_name
        text last_name
        text image
        timestamptz email_verified_at
        timestamptz created_at
        timestamptz updated_at
    }
    auth_identities {
        uuid id PK
        uuid user_id FK
        text provider
        text provider_account_id
        text provider_email
        text password_hash
        timestamptz created_at
        timestamptz updated_at
    }
    sessions {
        uuid id PK
        uuid user_id FK
        timestamptz expires_at
        timestamptz revoked_at
        inet ip_address
        text user_agent
        text browser
        text browser_version
        text os
        text device_type
        text country_code
        text city
        timestamptz last_seen_at
        timestamptz created_at
        timestamptz updated_at
    }
    usage_counters {
        uuid user_id PK, FK
        date usage_day
        integer daily_count
        bigint total_count
        timestamptz created_at
        timestamptz updated_at
    }
```

`auth_identities` has two composite uniques: `(provider, provider_account_id)` and `(user_id, provider)`.

### Payment ownership

```mermaid
erDiagram
    users ||--o{ payment_customers : "RESTRICT on delete"
    users ||--o{ payment_subscriptions : "RESTRICT on delete"
    users |o--o{ payment_transactions : "RESTRICT on delete"
    users |o--o{ payment_events : "SET NULL on delete"

    users {
        uuid id PK
        text email UK
    }
    payment_customers {
        text environment PK
        text customer_id PK
        uuid user_id FK
        text email
        text status
        text last_event_id
        timestamptz last_occurred_at
        timestamptz created_at
        timestamptz updated_at
    }
    payment_subscriptions {
        text environment PK
        text subscription_id PK
        uuid user_id FK
        text customer_id
        text address_id
        text status
        text price_id
        text currency_code
        text scheduled_action
        timestamptz scheduled_effective_at
        timestamptz scheduled_resume_at
        timestamptz cancel_requested_at
        timestamptz current_period_start
        timestamptz current_period_end
        timestamptz next_billed_at
        timestamptz canceled_at
        timestamptz paused_at
        timestamptz started_at
        text last_event_id
        timestamptz last_occurred_at
        timestamptz created_at
        timestamptz updated_at
    }
    payment_transactions {
        text environment PK
        text transaction_id PK
        uuid user_id FK "nullable"
        text subscription_id
        text customer_id
        text address_id
        text status
        text origin
        text invoice_number
        text currency_code
        bigint subtotal_minor
        bigint discount_minor
        bigint tax_minor
        bigint total_minor
        timestamptz billed_at
        text last_event_id
        timestamptz last_occurred_at
        timestamptz created_at
        timestamptz updated_at
    }
    payment_events {
        text event_id PK
        text environment
        text event_type
        timestamptz occurred_at
        text notification_id
        text source
        uuid user_id FK "nullable"
        text customer_id
        text subscription_id
        text transaction_id
        jsonb payload
        text status
        integer attempts
        timestamptz next_attempt_at
        timestamptz claimed_at
        text last_error
        timestamptz applied_at
        timestamptz created_at
        timestamptz updated_at
    }
```

### Payment detail links

```mermaid
erDiagram
    payment_customers ||--o{ payment_addresses : "customer_id text no FK"
    payment_customers ||--o{ payment_methods : "customer_id text no FK"
    payment_subscriptions ||--o{ payment_transactions : "subscription_id text no FK"

    payment_customers {
        text environment PK
        text customer_id PK
    }
    payment_addresses {
        text environment PK
        text address_id PK
        text customer_id "no FK"
        text country_code
        text first_line
        text second_line
        text region
        text city
        text postal_code
        text description
        text status
        text last_event_id
        timestamptz last_occurred_at
        timestamptz created_at
        timestamptz updated_at
    }
    payment_methods {
        text environment PK
        text payment_method_id PK
        text customer_id "no FK"
        text address_id
        text type
        text brand
        text last4
        integer expiry_month
        integer expiry_year
        text paypal_email
        text origin
        text status
        timestamptz saved_at
        text last_event_id
        timestamptz last_occurred_at
        timestamptz created_at
        timestamptz updated_at
    }
    payment_subscriptions {
        text environment PK
        text subscription_id PK
    }
    payment_transactions {
        text environment PK
        text transaction_id PK
        text subscription_id "no FK"
        text customer_id "no FK"
    }
```

Every payment table's primary key is an `(environment, id)` pair, and links between payment tables are text IDs without foreign keys — ownership checks happen in the service layer ([Payments and Usage](payments-and-usage.md)). Every payment row carries `last_event_id` + `last_occurred_at`; upserts only apply when the incoming `occurred_at` is newer (or the same event replays), the stale guard that makes out-of-order webhook delivery safe.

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

## sqlc workflow

Schema = `database/migrations/` (all up files); queries = `database/queries/*.sql` (one file per table, `-- name:` comments double as the datastore metric operation labels). Regenerate with `make sqlc-generate` (pinned sqlc v1.31.1 via `make sqlc-install`) — never hand-edit `internal/platform/db/sqlc/`. New schema goes through `make migrate-create`, then `make migrate-up` locally, then regenerate.

## See also

- [Payments and Usage](payments-and-usage.md) · [Cache](cache.md) · [Testing](../guides/testing.md)
