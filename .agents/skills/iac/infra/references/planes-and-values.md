# Planes and values: ledgers, envs/.env, Floci vs AWS

Use this file to decide whether a change belongs in the declaration (shape) or in `envs/.env` (placement/credentials), and what each plane requires.

## Split

| | Shape — committed | Placement — gitignored |
|---|---|---|
| Where | `orbit.yaml` components + `schema.resources`; `variables.tf` types/validation | `iac/infra/envs/.env` (from `.env.example`, via `make env`) |
| Carries | ledger entries: names, sizes, versions, topology | subnet/security-group IDs, master credentials, Atlas keys/project/CIDRs, region |
| Changes | PR, reviewed like code | per-machine/plane, never committed |

`make env` copies `.env.example` → `envs/.env` only if missing, never overwriting. `docker/*/.env` files set local twin ports only.

## Ledgers

Each map is optional; a run needs at least one non-empty. Duplicate names inside one ledger are validation errors.

| Map | Entry fields | Defaults when omitted |
|---|---|---|
| `queues` | `name`, `dlq`, `max_receive_count` | `""`, `0` |
| `cache_clusters` | `name`, `engine`, `major_engine_version`, `max_data_storage_gb`, `max_ecpu_per_second` | `redis`, `7`, `5`, `5000` |
| `atlas_clusters` | `name`, `region`, `tier` | `tier = "M0"`; region required |
| `db_clusters` | `name`, `engine`, `engine_version`, `database_name`, `port`, `min_acu`, `max_acu`, `num_read_replicas`, `storage_encrypted`, `backup_retention_days`, `deletion_protection`, `skip_final_snapshot` | `aurora-postgresql`, `16.4`, `5432`, `0` replicas, encryption on, `7` days |

Validation laws (`variables.tf`, mirrored in the `orbit.yaml` schema):

- Queues: name `[A-Za-z0-9_-]{1,75}.fifo`, unique. `dlq` must be in the same ledger, needs `max_receive_count` 1–1000, no self-redrive, targets terminal.
- Cache: name `[a-z][a-z0-9-]{0,39}`, unique; engine `redis` only; version is a major like `7`; storage 1–5000 GB; throughput 1000–15000000 ECPU/s.
- Atlas: name follows the cache law; region like `AP_SOUTHEAST_2`; tier `M0` only.
- Aurora: `aurora-postgresql` only; name follows the cache law; ACUs 0.5–128 in 0.5 steps, `max_acu >= min_acu`; port 1–65535; backup retention 1–35 days; readers ≥ 0.

Shared queue settings on the root: `visibility_timeout_seconds` (default 300, range 0–43200), `message_retention_seconds` (default 1209600 = 14 days, range 60–1209600).

## Values file

Required only when that fabric's ledger is non-empty. The queue fabric needs no credentials.

| Key | Fabric | Rule |
|---|---|---|
| `AWS_REGION` | all | region code, e.g. `ap-southeast-2` |
| `CACHE_SUBNET_IDS` | cache | comma-separated subnet IDs; required |
| `CACHE_SECURITY_GROUP_IDS` | cache | optional comma-separated IDs |
| `DB_MASTER_USERNAME` | Aurora | non-empty |
| `DB_MASTER_PASSWORD` | Aurora | ≥ 16 characters |
| `DB_SUBNET_IDS` | Aurora | comma-separated subnet IDs; required |
| `DB_SECURITY_GROUP_IDS` | Aurora | optional comma-separated IDs |
| `MONGODB_ATLAS_PUBLIC_KEY` | Atlas | ≥ 8 characters; AWS plane only |
| `MONGODB_ATLAS_PRIVATE_KEY` | Atlas | ≥ 16 characters; AWS plane only |
| `MONGODB_ATLAS_PROJECT_ID` | Atlas | 24-character hex; AWS plane only |
| `ATLAS_DB_USERNAME` | Atlas | non-empty; AWS plane only |
| `ATLAS_DB_PASSWORD` | Atlas | ≥ 16 characters; AWS plane only |
| `ATLAS_IP_CIDRS` | Atlas | comma-separated IPv4/IPv6 CIDRs; required; AWS plane only |

The driver passes these as `TF_VAR_*`; secret values never print in receipts (lengths/fingerprints only).

## Plane switch

Selected per Orbit verb by `--plane floci|aws`, default Floci. Mechanically: the driver injects `TF_VAR_emulator_endpoint` from the plane endpoint on Floci only (`planes: [floci]` in `orbit.yaml`); empty/absent means real AWS.

| | Floci (default) | Real AWS |
|---|---|---|
| Endpoint | `http://localhost:4566` (SQS, ElastiCache) | region defaults |
| Apply | auto-approved | interactive confirmation |
| State | emulator S3 bucket | versioned S3 in the caller's account (`detectai-infra-tfstate-<account>`) |
| Identity | emulated account | `detectai-infra-seeder`, MFA-gated, session cached |
| Atlas | skipped — empty ledger, no API calls, keys not required | real MongoDB Cloud |

Floci must be running for a Floci run: `make floci-up` from the repo root. The driver probes `/_localstack/health` (2s timeout) and fails with a start hint if it does not answer.
