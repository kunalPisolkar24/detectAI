# Manifest: orbit.yaml anatomy

Use this file when editing repo-root `orbit.yaml`. The driver implementation is external; this file documents the declaration only.

## Top level

| Key | Meaning |
|---|---|
| `version: 1` | manifest schema version |
| `project: detectai` | value substituted as `${project}` in names/roles |
| `defaults` | `region: ap-southeast-2`; `seeder_policy: [state_bucket]`; `inject` rules applied to every stack (region → `TF_VAR_aws_region`, slug → `TF_VAR_service_slug`) |
| `planes` | `floci` (endpoint `http://localhost:4566`), `aws: {}`, `dev: {}` — selected per verb, default floci |
| `policies` | named IAM statement lists: `state_bucket` (S3 state), `infra_fabric` (SQS / ElastiCache / RDS fabric actions), `service_secrets` (Secrets Manager + SSM). ARNs use `${region}`, `${account}`, `${bucket}`, `${resources:<type>}` placeholders scoped to the stack's declared resources |
| `schema.resources` | resource types: `tf_module`, `tf_var`, optional `planes:` gate, `attributes` (type / required / enum / pattern / min / max / ref) |
| `layers` | ordered stacks and components, below |

## Schema resources

| Type | `tf_module` | `tf_var` | Constraints |
|---|---|---|---|
| `sqs_queue` | `queues` | `queues` | `name` required; `dlq` ref `sqs_queue`; `max_receive_count` int 1–1000 |
| `elasticache_serverless` | `elasticache` | `cache_clusters` | `name` required; `engine` enum `[redis]`; storage 1–5000; ECPU 1000–15000000 |
| `mongodbatlas_cluster` | `atlas` | `atlas_clusters` | `planes: [aws]`; `name` required; `region` pattern `^[A-Z]{2}_[A-Z]+_[0-9]+$`; `tier` enum `[M0]` |
| `aurora_cluster` | `aurora` | `db_clusters` | `name` required; `engine` enum `[aurora-postgresql]`; port 1–65535; ACU min 0.5; backup 1–35; readers 0–15 |
| `secrets_blob` | — | `blob` (`tf_var_shape: values`) | `keys` required list; `optional_keys` |
| `ssm_parameters` | — | `ssm_parameters` (`tf_var_shape: values`) | `keys` required list; `optional_keys` |

Attribute defaults live in the owning root's `variables.tf` (see `iac-infra` `planes-and-values.md`). Changing a constraint means editing schema + `variables.tf` + the mocked test together.

## Layers, stacks, components

| Layer | Planes | Stacks | Components |
|---|---|---|---|
| `infra` | floci, aws (inject gated to floci) | `infra` | `db`, `cache`, `queue`, `mongo` |
| `secrets` | floci, aws | `chats`, `document-parser`, `inference`, `payment-webhook`, `users`, `scheduler`, `workers` | per-stack `secrets_blob` + `ssm_parameters` |
| `deployment` | `[dev]` | none (stacks are the `secrets` slugs) | one per service; `compose` → `services/<svc>/infra/compose/compose.yml` |
| `observability` | floci, aws | `observability` | `observability` |

Stack fields: `name`, `slug`, `seeder_role` (`${project}-<slug>-seeder`), `driver: terraform`, `seeder_policy`, `values` (path to the env file), `terraform` (root path), optional `tags`. Infra stack: `values: iac/infra/envs/.env`, `terraform: iac/infra/terraform`, seeder `${project}-infra-seeder`. Observability stack: `values: iac/observability/envs/.env`, `terraform: iac/observability/terraform`.

Component fields (infra layer): `id`, `label`, `stack`, `resources` (`type` / `name` / `attributes`), `provides` (output names), `compose` (Docker twin path). Deployment components add `consumes` (`key`, `stack`, `output`, `item`, `optional`) and optional `depends_on` (scheduler, workers → users).

Production infra attributes: `db` = `${project}-dev-users` (`aurora-postgresql` 16.4, `users_db`, 5432, 0.5–1 ACU, 0 readers, encrypted, 7-day backups, no deletion protection, skip final snapshot); `cache` = `${project}-dev-cache` (redis 7, 5 GB, 5000 ECPU/s); `queue` = `payment_events.fifo` (dlq `payment_events_dlq.fifo`, max_receive_count 5) + terminal `payment_events_dlq.fifo`; `mongo` = `${project}-dev-mongo` (`AP_SOUTHEAST_2`, `M0`).

## Inject rules

Shape: `{var: TF_VAR_<name>, manifest: <field> | values: <ENV_KEY> | value: <literal>, default?: …, format?: csv_json, planes?: […]}`.

| Example | Effect |
|---|---|
| `{var: TF_VAR_aws_region, manifest: region}` (defaults) | region into every stack |
| `{var: TF_VAR_service_slug, manifest: slug}` (defaults) | stack slug into per-service roots |
| `{var: TF_VAR_emulator_endpoint, manifest: plane_endpoint, planes: [floci]}` | emulator endpoint present only on floci; absence selects real AWS |
| `{var: TF_VAR_atlas_private_key, values: MONGODB_ATLAS_PRIVATE_KEY, default: unused, planes: [aws]}` | Atlas keys read from `envs/.env`, AWS plane only |
| `{var: TF_VAR_secret_recovery_window, value: "0", planes: [floci]}` + `values: SECRET_RECOVERY_WINDOW` on aws | plane-split literal vs. env value |
| `{var: TF_VAR_cache_subnet_ids, values: CACHE_SUBNET_IDS, format: csv_json, default: ""}` | comma-separated env value parsed to a JSON list |

## Editing rules

- Declaration only: names, shapes, wiring, file pointers. Secret values never enter the manifest.
- New stack: name/slug/seeder role, `values` pointer, `terraform` root, components, injects for its plane values.
- New infra fabric entry: edit the component's `resources` (see `iac-infra` `ledgers-and-modules.md`); removals plan as destroys where state exists.
