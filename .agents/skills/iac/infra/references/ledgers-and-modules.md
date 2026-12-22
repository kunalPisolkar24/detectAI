# Ledgers and modules: placement, count gates, consumers

Use this file to decide where a new fabric entry or module change belongs.

## Flow

```text
orbit.yaml infra components ──driver + schema.resources──▶ ledger maps (TF_VARs)
  ──▶ terraform/main.tf: one count-gated module per ledger
  ──▶ module outputs (fabric contract) ──▶ orbit.yaml deployment consumes
```

The driver turns each `orbit.yaml` component's `resources` into the matching ledger map. `schema.resources` binds a resource type to its `tf_module` and `tf_var`; `variables.tf` carries the validation laws (see [planes-and-values](planes-and-values.md)).

## Components

Layer `infra`, stack `infra` (`values: iac/infra/envs/.env`, `terraform: iac/infra/terraform`). One component per fabric:

| Component | Resource type | Ledger var | Module | Provides |
|---|---|---|---|---|
| `db` | `aurora_cluster` | `db_clusters` | `modules/aurora` | `db_connection_urls` |
| `cache` | `elasticache_serverless` | `cache_clusters` | `modules/elasticache` | `cache_endpoint_urls` |
| `queue` | `sqs_queue` | `queues` | `modules/queues` | `queue_urls` |
| `mongo` | `mongodbatlas_cluster` | `atlas_clusters` | `modules/atlas` | `atlas_connection_uris` |

Each component also names its Docker twin under `compose:` (`iac/infra/docker/<twin>/compose.yml`).

## Count gates

| Ledger | Gate in `main.tf` | Empty ledger |
|---|---|---|
| `queues` | `length(var.queues) > 0` | no queue module |
| `cache_clusters` | `length(var.cache_clusters) > 0` | no cache module |
| `atlas_clusters` | `length(var.atlas_clusters) > 0` | no Atlas module; aliased provider `mongodbatlas.fabric` stays unconfigured |
| `db_clusters` | `length(var.db_clusters) > 0` | no Aurora module |

An empty map is the off switch, not an error — but a run with all four empty is invalid. Entries removed from a previously applied ledger plan as destroys.

## Consumers (deployment layer)

The `deployment` layer (`planes: [dev]`) wires module outputs into service compose env vars, all `optional: true`:

| Env key | From infra output | Item | Consumer |
|---|---|---|---|
| `MONGO_URI` | `atlas_connection_uris` | `${project}-dev-mongo` | chats |
| `REDIS_ENDPOINT` | `cache_endpoint_urls` | `${project}-dev-cache` | chats, users |
| `QUEUE_URL` | `queue_urls` | `payment_events.fifo` | payment-webhook |
| `PAYMENTS_QUEUE_URL` | `queue_urls` | `payment_events.fifo` | workers |
| `DATABASE_URL` | `db_connection_urls` | `${project}-dev-users` | users |

## Adding or changing a fabric entry

1. Declare or edit the component resource in `orbit.yaml` (attributes limited by `schema.resources`).
2. If the shape itself changes, edit the module under `terraform/modules/<fabric>/` and the validation in `variables.tf` + the `orbit.yaml` schema together.
3. Update `terraform/tests/<fabric>.tftest.hcl` alongside — the `fabric` output is asserted there.
4. Run the offline gate (see [testing](testing.md)). Plane values go in `envs/.env`, never in the declaration (see [planes-and-values](planes-and-values.md)).

New fabric (fifth module): add the schema resource, ledger variable + validation, count-gated module call, component, `fabric` output, mocked test, and consumer wiring — in that order.
