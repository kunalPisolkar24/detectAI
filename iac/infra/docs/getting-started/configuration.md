# Configuration

Infra has two inputs and no hidden ones: the driver supplies four **fabric ledgers** as Terraform variable maps, and `envs/.env` holds **plane-specific values and credentials**. Each `docker/*/.env` sets **local port overrides** for the twins. Nothing is re-read mid-run.

## The inputs

| Input | Owns | Committed? |
|------|------|------------|
| Fabric ledgers (driver-supplied `TF_VAR_*` maps) | Which fabrics exist and their shape | No — supplied by the driver at run time |
| `envs/.env` | Credentials, placement, explicit CIDRs, region | No — `.env.example` is the template |
| `docker/*/.env` | Host ports for the local twins | Yes |

## The fabric ledgers

Four variable maps, one per fabric. Each is optional — an empty map plans no module — but a run needs at least one non-empty map. The name is the identity within its own ledger; a name may not appear twice. The Atlas map is empty on Floci (no emulator); the driver fills it only for the AWS plane.

| Map (Terraform variable) | Entry fields | Defaults applied when omitted |
|--------|--------|-------------------------------|
| `queues` | `name`, `dlq`, `max_receive_count` | `dlq = ""`, `max_receive_count = 0` |
| `cache_clusters` | `name`, `engine`, `major_engine_version`, `max_data_storage_gb`, `max_ecpu_per_second` | `redis`, `7`, `5`, `5000` |
| `atlas_clusters` | `name`, `region`, `tier` | `tier = "M0"`; region is required |
| `db_clusters` | `name`, `engine`, `engine_version`, `database_name`, `port`, `min_acu`, `max_acu`, `num_read_replicas`, `storage_encrypted`, `backup_retention_days`, `deletion_protection`, `skip_final_snapshot` | `aurora-postgresql`, `16.4`, `5432`, `0` replicas, encryption on, `7` days, no deletion protection, final snapshot skipped |

The ledger laws are enforced by the variable validation in `terraform/variables.tf` before anything is planned:

- A `dlq` must name a queue in the same ledger, and `max_receive_count` (1–1000) is then required.
- Redrive targets are terminal — a DLQ may not have a DLQ of its own, and a queue may not redrive to itself.
- Cache names are lowercase DNS-style; `major_engine_version` is a major version like `7`; storage is `1`–`5000` GB and throughput `1000`–`15000000` ECPU/s.
- Atlas regions use names like `AP_SOUTHEAST_2`, and `M0` is the only tier.
- Aurora is pinned to `aurora-postgresql`; ACUs are `0.5`–`128` in `0.5` steps with `max_acu >= min_acu`, replica count is non-negative, and backup retention is `1`–`35` days.

See [Fabrics](../concepts/fabrics.md) for what each ledger becomes.

To run with a subset of the fabrics, the driver simply supplies empty maps for the rest — the `count` gates in `main.tf` skip those modules entirely. A fabric removed from a previously applied ledger is planned as a destroy, so treat ledger changes as real changes on any plane with existing state.

## The values file

Every value is a plain `KEY=value` line. Unknown keys are ignored; values are only required for fabrics whose ledger map is non-empty. With all four ledgers supplied, the full set is:

| Key | Used by | Rule |
|-----|---------|------|
| `AWS_REGION` | state bucket + AWS fabrics | Plain region code, e.g. `ap-southeast-2` |
| `CACHE_SUBNET_IDS` | cache | Comma-separated subnet IDs; required when a cache is supplied |
| `CACHE_SECURITY_GROUP_IDS` | cache | Optional comma-separated security group IDs |
| `DB_MASTER_USERNAME` | Aurora | Non-empty; master user |
| `DB_MASTER_PASSWORD` | Aurora | At least 16 characters |
| `DB_SUBNET_IDS` | Aurora | Comma-separated subnet IDs; required when Aurora is supplied (one per AZ) |
| `DB_SECURITY_GROUP_IDS` | Aurora | Optional comma-separated security group IDs |
| `MONGODB_ATLAS_PUBLIC_KEY` | Atlas | At least 8 characters |
| `MONGODB_ATLAS_PRIVATE_KEY` | Atlas | At least 16 characters |
| `MONGODB_ATLAS_PROJECT_ID` | Atlas | 24-character hex string |
| `ATLAS_DB_USERNAME` | Atlas | Non-empty |
| `ATLAS_DB_PASSWORD` | Atlas | At least 16 characters |
| `ATLAS_IP_CIDRS` | Atlas | Comma-separated IPv4/IPv6 CIDRs; required when Atlas is supplied |

The queue fabric needs no credentials. Cache and Aurora values are checked only for supplied fabrics, so an empty ledger map removes its required keys. Atlas values are required only on the AWS plane — on Floci the Atlas map is empty and none of these keys are needed. All of them are passed to Terraform as `TF_VAR_*` entries; secret values never print in driver receipts.

### Values to Terraform variables

| Input | Becomes |
|-------|---------|
| `AWS_REGION` | `TF_VAR_aws_region` |
| `queues` ledger map | `TF_VAR_queues` map |
| `cache_clusters` ledger map | `TF_VAR_cache_clusters` map |
| `atlas_clusters` ledger map | `TF_VAR_atlas_clusters` map |
| `db_clusters` ledger map | `TF_VAR_db_clusters` map |
| `DB_MASTER_*`, `DB_*` | `TF_VAR_db_master_username`, `TF_VAR_db_master_password`, `TF_VAR_db_subnet_ids`, `TF_VAR_db_security_group_ids` |
| `CACHE_*` | `TF_VAR_cache_subnet_ids`, `TF_VAR_cache_security_group_ids` |
| `MONGODB_ATLAS_*`, `ATLAS_*` | The `TF_VAR_atlas_*` family |
| Floci plane | `TF_VAR_emulator_endpoint` |

## The plane flick

The driver picks the plane by what it supplies: a non-empty `TF_VAR_emulator_endpoint` means the Floci emulator (test credentials, auto-approved apply there is the driver's call), empty or unset means real AWS with region defaults and interactive confirmation. `var.emulator_endpoint` is the single switch the root reads.

| Plane | Endpoints | Apply |
|-------|------|-------|
| `floci` | `http://localhost:4566` for SQS, ElastiCache and RDS | Auto-approved |
| `aws` | Region defaults | Interactive confirmation |

Atlas is the exception: it has no emulator and is AWS-only. The driver sends an empty `atlas_clusters` map on Floci — the aliased provider stays unconfigured and no MongoDB Cloud API is called. On the AWS plane, a supplied cluster is real MongoDB Cloud and its keys are required.

## The input surfaces at a glance

```mermaid
graph TB
    subgraph INPUTS["inputs"]
        LEDG["driver-supplied<br/>ledger maps"]
        ENV["envs/.env<br/>plane values"]
        PORTS["docker/*/.env<br/>host ports"]
    end

    LEDG --> DRIVE["driver<br/>validate → TF_VAR overlay → terraform"]
    ENV --> DRIVE
    DRIVE --> PLAN["terraform plan<br/>queues · cache · atlas · aurora"]
    PORTS --> TWINS["docker compose<br/>local twins only"]
```

## How a value resolves

```mermaid
graph TB
    START(["start: driver run"]) --> DECL{"ledgers supplied<br/>and a fabric present?"}
    DECL -->|"no"| ERR["error + fix line<br/>exit 1"] --> HALT(["end: nothing planned"])
    DECL -->|"yes"| FLICK{"emulator endpoint?"}
    FLICK -->|"floci"| EMU["emulator endpoint set<br/>AWS calls use test creds"]
    FLICK -->|"aws"| REAL["region defaults<br/>carrier session credentials"]
    EMU --> CHECK{"required values for<br/>the supplied fabrics present?"}
    REAL --> CHECK
    CHECK -->|"no"| ERR
    CHECK -->|"yes"| TF["TF_VAR_* overlay<br/>→ terraform variables"] --> END(["end: plan proceeds"])
```

## Local ports

Each twin has its own `.env` in `iac/infra/docker/<name>/`. The compose files declare no networks or container names, so they can be included from a service's own compose stack.

| Twin | File | Port key | Default |
|------|------|----------|---------|
| ElasticMQ | `elasticmq/.env.example` | `ELASTICMQ_PORT` / `ELASTICMQ_UI_PORT` | 9324 / 3001 |
| MongoDB | `mongo/.env` | `MONGO_PORT` | 27017 |
| Redis | `redis/.env` | `REDIS_PORT` | 6379 |

## Next Steps

- **[Quick Start](quickstart.md)** — fill the file, then run the gate
- **[Docker Twins](../concepts/docker-twins.md)** — what the local ports point at
- **[Terraform Layout](../reference/terraform.md)** — where the variables land
