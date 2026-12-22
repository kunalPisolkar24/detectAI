# Mongo: Atlas fabric

Use this file for `atlas_clusters` ledger entries, `modules/atlas`, and the MongoDB twin. The twin is a plain local MongoDB, not an Atlas stand-in.

## Terraform contract

`mongodbatlas_advanced_cluster` via the aliased provider `mongodbatlas.fabric`, configured only when the ledger is non-empty.

| Contract | Value |
|---|---|
| Tier | `M0` (Free) only — dev/demo only: shared, ~512 MB, no backups/private endpoints, one cluster per account |
| Shape | `REPLICASET`, `TENANT` on `AWS`, priority 7 |
| Region | Atlas names like `AP_SOUTHEAST_2`, never AWS region codes |
| Identity | one project-scoped SCRAM user, `readWrite` on `chat_db` (`ATLAS_DB_USERNAME`/`ATLAS_DB_PASSWORD`) |
| Access | explicit IPv4/IPv6 CIDRs (`ATLAS_IP_CIDRS`); no open default |
| Keys | `MONGODB_ATLAS_PUBLIC_KEY` / `_PRIVATE_KEY` / `_PROJECT_ID` (24-hex), AWS plane only |

Outputs: `connection_uris` (sensitive `mongodb+srv://…/chat_db`), `standard_connection_uris` (sensitive `mongodb://` SRV fallback), `access_list_cidrs`, `fabric` — keyed by cluster name.

## Plane notes

Atlas has no emulator. On Floci the driver sends an empty Atlas map: the module is count-gated off, the provider stays unconfigured, no MongoDB Cloud API is called, and no Atlas keys are required. On AWS the keys above are mandatory and every plan is real — review it.

## Docker twin

`docker/mongo/` — port 27017 (`MONGO_PORT`), `mongo_data` volume persists across down/up. Stands in for the document store only; there is no Atlas twin, so Atlas-only behavior (access lists, SCRAM provisioning, SRV) is untested locally. See [docker-twins](docker-twins.md).

## Consumers

`MONGO_URI` ← `atlas_connection_uris[${project}-dev-mongo]` → chats (deployment layer, optional).

## Test

`terraform/tests/atlas.tftest.hcl` (mocked AWS + Atlas providers) asserts `M0`, Atlas region, `REPLICASET`, SCRAM user, explicit CIDRs, and that an empty ledger plans no Atlas module.
