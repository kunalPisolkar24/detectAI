# Values — ledgers, env, plane

The driver supplies four ledger maps (shape) as Terraform variables; the
gitignored `envs/.env` carries plane values. `docker/*/.env` sets local ports
only. Full key tables: `iac/infra/docs/getting-started/configuration.md`.

## The ledgers

Four variable maps; each is optional, but a run needs at least one non-empty.
Duplicate names within a ledger are errors (enforced by variable validation
in `terraform/variables.tf`).

| Map | Entry fields | Defaults when omitted |
|---------|--------|-----------------------|
| `queues` | `name`, `dlq`, `max_receive_count` | `""`, `0` |
| `cache_clusters` | `name`, `engine`, `major_engine_version`, `max_data_storage_gb`, `max_ecpu_per_second` | `redis`, `7`, `5`, `5000` |
| `atlas_clusters` | `name`, `region`, `tier` | `tier = "M0"`; region required |
| `db_clusters` | `name`, `engine`, `engine_version`, `database_name`, `port`, `min_acu`, `max_acu`, `num_read_replicas`, `storage_encrypted`, `backup_retention_days`, `deletion_protection`, `skip_final_snapshot` | `aurora-postgresql`, `16.4`, `5432`, `0` replicas, encryption on, `7` days |

Rules the validation enforces:

- Queue names are `[A-Za-z0-9_-]{1,75}.fifo`, unique within the ledger.
- A `dlq` must be in the same ledger; it needs `max_receive_count` 1–1000;
  no self-redrive; targets are terminal.
- Cache names are `[a-z][a-z0-9-]{0,39}`, unique; `major_engine_version` is a
  major version like `7`; storage is 1–5000 GB and throughput 1000–15000000
  ECPU/s; engine must be `redis`.
- Atlas names follow the cache name law; regions look like `AP_SOUTHEAST_2`;
  tier must be `M0`.
- Aurora is `aurora-postgresql` only; ACUs are `0.5`–`128` in `0.5` steps
  with `max_acu >= min_acu`; backup retention `1`–`35` days.

Atlas needs no local workaround: the driver sends an empty Atlas map on
Floci, so its keys are not required there and no MongoDB Cloud API is called.
To run a subset of fabrics, supply empty maps for the rest — the `count`
gates skip those modules. Fabrics removed from a previously applied ledger
are planned as destroys, so ledger changes are real changes wherever state
exists.

## The values file

`make env` copies `.env.example` → `envs/.env` (plus each docker twin's
`.env` from its `.env.example`) if missing, never overwriting. Values are
required only when their fabric's ledger map is non-empty; the queue fabric
needs no credentials.

| Key | Fabric | Rule |
|-----|--------|------|
| `AWS_REGION` | all | Plain region code |
| `CACHE_SUBNET_IDS` | cache | Comma-separated subnet IDs; required |
| `CACHE_SECURITY_GROUP_IDS` | cache | Optional comma-separated IDs |
| `DB_MASTER_USERNAME` | Aurora | Non-empty |
| `DB_MASTER_PASSWORD` | Aurora | ≥ 16 characters |
| `DB_SUBNET_IDS` | Aurora | Comma-separated subnet IDs; required |
| `DB_SECURITY_GROUP_IDS` | Aurora | Optional comma-separated IDs |
| `MONGODB_ATLAS_PUBLIC_KEY` | Atlas | ≥ 8 characters |
| `MONGODB_ATLAS_PRIVATE_KEY` | Atlas | ≥ 16 characters |
| `MONGODB_ATLAS_PROJECT_ID` | Atlas | 24-character hex |
| `ATLAS_DB_USERNAME` | Atlas | Non-empty |
| `ATLAS_DB_PASSWORD` | Atlas | ≥ 16 characters |
| `ATLAS_IP_CIDRS` | Atlas | Comma-separated IPv4/IPv6 CIDRs; required |

With all four ledgers supplied, the full set is required. The driver passes
them as `TF_VAR_*` entries; secret values never print in its receipts.

## The plane switch

The driver picks the plane by whether it supplies an emulator endpoint:

| | Floci (default) | Real AWS |
|---|---|---|
| Endpoints | `http://localhost:4566` for SQS + ElastiCache | Region defaults |
| Apply | Auto-approved | Interactive confirmation |
| State | Emulator S3 bucket | Versioned S3 in the caller's account |
| Carrier | Emulated account | `detectai-infra-seeder`, MFA-gated, cached 12 h |
| Atlas | Skipped (no state, no API calls) | Real MongoDB Cloud |

Floci must be running for a Floci driver run (`make -C ../.. floci-up` from
`iac/infra/`): the driver probes `/_localstack/health` with a 2-second
timeout and fails with a start hint.

## Local twin ports

| Twin | `.env` source | Keys / defaults |
|------|---------------|-----------------|
| ElasticMQ | `docker/elasticmq/.env.example` | `ELASTICMQ_PORT=9324`, `ELASTICMQ_UI_PORT=3001` |
| MongoDB | `docker/mongo/.env` | `MONGO_PORT=27017` |
| Redis | `docker/redis/.env` | `REDIS_PORT=6379` |
| Postgres | `docker/postgres/.env` | `POSTGRES_PORT=5432` |

The compose files declare no networks or container names, so services can
include them without collisions.
