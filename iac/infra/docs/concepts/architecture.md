# Architecture

This document explains how one driver run becomes a governed change on a plane. Read the [Quick Start](../getting-started/quickstart.md) first if nothing has run yet.

## What this stack is

A set of shared fabrics, not a service. There is no committed declaration: the driver supplies four ledger maps (queues, cache, Atlas, Aurora) as Terraform variables, `envs/.env` supplies their plane-specific values, and one Terraform root plans each supplied fabric. Plane runs happen driver-side (Orbit wiring pending); the root is stateless between runs — state lives in an S3 bucket the driver configures, and every acting verb rides a converged seeder role. This page covers the infra side of that seam.

## The component map

```mermaid
graph TB
    subgraph DECL["driver-supplied ledgers"]
        Q["queues map"]
        C["cache_clusters map"]
        A["atlas_clusters map"]
        D["db_clusters map"]
    end

    subgraph ROOT["terraform root — main.tf"]
        MQ["module queues<br/>count = queues > 0"]
        MC["module elasticache<br/>count = caches > 0"]
        MA["module atlas<br/>count = clusters > 0"]
        MD["module aurora<br/>count = databases > 0"]
    end

    subgraph AWS["AWS plane — provider aws"]
        SQS["aws_sqs_queue<br/>.terminal + .redrive_source"]
        Redis["serverless cache"]
        Aurora["DB subnet group +<br/>cluster + serverless instances"]
    end

    subgraph PUBLIC["public API — mongodbatlas.fabric"]
        Atlas["advanced_cluster +<br/>database_user + access_list"]
    end

    Q --> MQ --> SQS
    C --> MC --> Redis
    D --> MD --> Aurora
    A --> MA --> Atlas
    MQ -.->|"one module for the whole ledger"| SQS
    MA -.->|"no emulator: AWS plane only"| Atlas
```

Each ledger maps to exactly one module. The `count` gate means an empty ledger plans no module at all — there is no "empty resource" fallback.

## What the driver contributes

| Step | What happens |
|------|--------------|
| Supply | Build the four ledger maps and the `TF_VAR_*` overlay from `envs/.env`; Terraform validation rejects bad names and missing values |
| Plane | Emulator endpoint or region defaults; on Floci, probe `/_localstack/health` within 2 seconds |
| Carrier | Resolve the plane account, converge the `detectai-infra-seeder` role, assume a session |
| State | Head the derived `detectai-infra-tfstate-<account>` bucket; create and version it if missing |
| Backend | Compose the plane's backend file, run `init -reconfigure` with it, then delete the temp file |
| Verb | Run Terraform with the `TF_VAR_*` overlay and the carrier credentials; destroy may purge state and drop the role |

There is no bootstrap command: the first run that needs the bucket or the role creates it.

## One driver run, end to end

```mermaid
sequenceDiagram
    autonumber
    participant U as you
    participant M as make (infra)
    participant T as driver
    participant A as aws CLI
    participant S as state bucket
    participant TF as terraform

    U->>M: (offline gate only, here)
    U->>T: plan on Floci
    T->>T: build ledger maps, parse envs/.env, validate supplied fabrics
    T->>T: probe emulator health (Floci only, 2s)
    T->>A: resolve plane account, converge seeder role, assume session
    A-->>T: carrier session
    T->>S: head bucket, create and version if missing
    T->>TF: init -reconfigure with the temp backend file
    TF-->>T: plan: queues=2, elasticache=1, atlas=1, aurora=1
    T-->>U: exit 0 + the plan
    note over T,S: the bucket and role are created on demand - no bootstrap step
    note over TF: Atlas is skipped on Floci - real API on the AWS plane only
```

Apply adds the approval rule: auto on Floci, interactive on real AWS. Destroy auto-approves on both, then optionally purges state and drops the seeder role.

## From ledgers to resources

```mermaid
graph TB
    START(["start: ledgers supplied"]) --> Q{"queues map non-empty?"}
    Q -->|"yes"| MQ["module queues<br/>count = 1"]
    Q -->|"no"| C{"cache_clusters non-empty?"}
    MQ --> C
    C -->|"yes"| MC["module elasticache<br/>count = 1"]
    C -->|"no"| A{"atlas_clusters non-empty?"}
    MC --> A
    A -->|"yes"| MA["module atlas<br/>count = 1"]
    A -->|"no"| D{"db_clusters non-empty?"}
    MA --> D
    D -->|"yes"| MD["module aurora<br/>count = 1"]
    D -->|"no"| NONE["no modules planned"]
    MD --> END(["end: terraform plan"])
    NONE --> END
```

## The two planes

| | Floci (default) | Real AWS |
|---|---|---|
| State | S3 on the emulator | S3 in the caller's account |
| AWS endpoints | `http://localhost:4566` with test credentials | Region defaults |
| Seeder role | Emulated account | Assumed with MFA, cached 12 hours |
| Atlas | Skipped entirely (no state, no API calls) | Real MongoDB Cloud |
| Apply | Auto-approved | Interactive confirmation |

Services stay endpoint-agnostic: `QUEUE_URL` / `AWS_ENDPOINT_URL_SQS`, `REDIS_ENDPOINT`, and `MONGO_URI` / `MONGO_DATABASE` decide which twin they talk to — the [Docker twins](docker-twins.md) locally, these fabrics on a plane.

## Next Steps

- **[Fabrics](fabrics.md)** — what each module creates and the contracts it emits
- **[Configuration](../getting-started/configuration.md)** — the ledgers and the values file in full
- **[Terraform Layout](../reference/terraform.md)** — variables, outputs, providers
