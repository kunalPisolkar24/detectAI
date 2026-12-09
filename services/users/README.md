# Users

ConnectRPC identity, session, and payment service backed by Postgres and Redis.

## Migrations

Schema lives in `database/migrations` as paired golang-migrate files (sequential, `000001` up). Locally:

```
make migrate-install   # pinned golang-migrate CLI (mk/migrate.mk)
make migrate-up        # apply against infra/environments/.env
make migrate-up-image  # same result via the built image's /app/migrate
```

The Docker image ships the pinned migrate binary (`/app/migrate`, v4.20.1 — keep in sync with `MIGRATE_VERSION` in `mk/migrate.mk`) and the SQL files (`/migrations`), so production applies schema with a one-off job from the service image instead of a host-installed CLI:

```
/app/migrate -path /migrations -database "$DATABASE_URL" up
```

`DATABASE_URL` comes from the service secrets plane; the command is identical locally (`make migrate-up-image` runs it against the local Postgres stack).

Rules for prod-bound migrations: expand/contract only — additive changes first, code tolerates old and new schema during rollout, destructive changes in a later release. Down files are for local/staging resets, not prod rollback.

## Payment events stuck or ignored

Ingest rejects structurally invalid payloads before insert (those events stay in SQS and reach `payment_events_dlq.fifo`). Events already in `payment_events` that fail processing stay in the DB: `failed`/`orphan` retry with backoff, then `ignored` is terminal. `users_payment_events_total{outcome}` counts every processed event.

Inspect stuck rows:

```sql
SELECT event_id, event_type, status, attempts, last_error, created_at
FROM payment_events
WHERE status IN ('received', 'orphan', 'failed', 'ignored')
ORDER BY created_at;
```

Replay one event after fixing the cause:

```sql
UPDATE payment_events
SET status = 'received', attempts = 0, next_attempt_at = now(),
    claimed_at = NULL, last_error = ''
WHERE event_id = '<event_id>';
```

`ignored` rows are kept at least 14 days before cleanup deletes them, matching the DLQ retention.
