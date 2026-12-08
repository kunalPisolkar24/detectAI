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
