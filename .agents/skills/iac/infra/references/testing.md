# Testing: offline gate and mocked contract tests

Use this file to verify an infra change. Everything here is offline: no plane, no credentials, no network.

## Offline gate

```sh
cd iac/infra
make fmt init validate test
```

| Target | Action |
|---|---|
| `make env` | copy `envs/.env.example` → `envs/.env` and each twin's `.env` if missing; never overwrites |
| `make fmt` | `terraform -chdir=terraform fmt -check -recursive -diff` |
| `make init` | remove `.terraform/terraform.tfstate`, then `init -backend=false -input=false` |
| `make validate` | `terraform validate` on the root and modules |
| `make test` | `terraform test` — the mocked contract tests |

`make init` clearing the backend record matters: a plane run leaves an S3 backend record in `.terraform/`, which a bare offline `init` would still consult. The gate is the PR gate — `dev` runs no CI. Never leave it red.

## Mocked contract tests

`terraform/tests/` uses `mock_provider` for AWS and Atlas, feeds a representative ledger through variables, and checks plan-time values only — no apply, no network. Each module's `fabric` output is the executable contract surface.

| File | Asserts |
|---|---|
| `queues.tftest.hcl` | FIFO, dedup off, 300s visibility, 14-day retention, one 5-attempt terminal redrive; empty ledger plans nothing |
| `elasticache.tftest.hcl` | Redis 7 serverless cache, 5 GB / 5000 ECPU/s ceilings; queue-less and fabric-less runs |
| `atlas.tftest.hcl` | `M0`, Atlas region, `REPLICASET`, SCRAM user, explicit CIDRs; empty ledger plans no Atlas module |
| `aurora.tftest.hcl` | Aurora PostgreSQL 16.4, Serverless v2 ACU range, one writer instance, no RDS Proxy; no queue or cache supplied |

## Rule

A supplied-shape change updates the module, its `fabric` output, and its `.tftest.hcl` together. A green gate proves shape and validation only — plane behavior (Floci emulation, real AWS) is proven by an Orbit plan, never by these tests.
