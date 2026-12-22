# Postgres: Aurora fabric

Use this file for `db_clusters` ledger entries, `modules/aurora`, and the Postgres twin.

## Terraform contract

`aws_rds_cluster` (`aurora-postgresql`, Serverless v2) plus one writer instance (`db.serverless`) and `num_read_replicas` reader instances. No RDS Proxy (`fabric.proxy_enabled = false`).

| Contract | Value |
|---|---|
| Engine | `aurora-postgresql` only, version from the entry (production: `16.4`) |
| Scaling | `min_acu`/`max_acu` 0.5–128 in 0.5 steps, `max_acu >= min_acu` (production: 0.5–1) |
| Replicas | one writer + `num_read_replicas` readers; `0` = writer only |
| Protection | storage encrypted by default; backup retention 1–35 days |
| Placement | master username/password, subnet and security-group IDs are plane values from `envs/.env`, never the ledger |

Production ledger (orbit.yaml `db` component): `users_db` on port 5432, 0.5–1 ACU, one instance, 7-day backups, `deletion_protection: false`, `skip_final_snapshot: true`.

Outputs: `endpoints`, `reader_endpoints`, `ports`, `connection_urls` (sensitive `postgresql://` with master credentials), `instance_identifiers`, `fabric` — keyed by cluster name.

## Plane notes

No emulator-specific behavior in this module: shape is the ledger on both planes, placement values differ. A Floci run still needs `DB_SUBNET_IDS` (use the emulator's default subnet) and a ≥16-char `DB_MASTER_PASSWORD` in `envs/.env`.

## Docker twin

`docker/postgres/` — `postgres:16-alpine`, port 5432 (`POSTGRES_PORT`), `postgres_data` volume persists across down/up. Compose defaults (`users` / `users_db` / local-only password) are local-dev stand-ins only. See [docker-twins](docker-twins.md).

## Consumers

`DATABASE_URL` ← `db_connection_urls[${project}-dev-users]` → users (deployment layer, optional). Schema, migrations, and the Postgres-vs-Redis ordering rules live in the users skill.

## Test

`terraform/tests/aurora.tftest.hcl` asserts Aurora PostgreSQL 16.4, Serverless v2 ACU range, one writer instance, no RDS Proxy, and a no-queue/no-cache run.
