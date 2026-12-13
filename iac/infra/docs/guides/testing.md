# Testing

Infra is verified offline: format checks, then mocked contract tests. Nothing here writes to a cloud account, needs a plane, or needs credentials.

## The verification ladder

```mermaid
graph LR
    START(["start: change to iac/infra/"]) --> FMT["make fmt<br/>terraform fmt -check"]
    FMT --> INIT["make init<br/>init -backend=false"]
    INIT --> VALID["make validate"]
    VALID --> TEST["make test<br/>mocked contract tests"]
    TEST --> OK{"all green?"}
    OK -->|"no"| FIX["fix and rerun"] --> FMT
    OK -->|"yes"| END(["end: ready for a driver run"])
```

## The gates

| Command | What it proves | Needs a plane? |
|---------|----------------|----------------|
| `make fmt` | Every `.tf` file is formatted (`fmt -check -recursive -diff`) | No |
| `make init` | Providers resolve; clears the recorded backend first | No |
| `make validate` | The root and all modules are valid Terraform | No |
| `make test` | Each fabric's supplied-ledger contract holds under `terraform test` | No |

`make init` removes `.terraform/terraform.tfstate` before running `init -backend=false`: a previous plane run leaves an S3 backend record there that a bare offline init would still consult.

## The mocked contract tests

`terraform/tests/` has one file per fabric. Each declares `mock_provider` for both AWS and MongoDB Atlas, feeds a representative ledger through variables, and asserts on plan-time values only — no apply, no network.

| File | Asserts |
|------|---------|
| `queues.tftest.hcl` | FIFO and dedup settings, 300s visibility, 14-day retention, one terminal redrive target with a 5-attempt budget; an empty ledger plans no module |
| `elasticache.tftest.hcl` | Redis 7 serverless cache with 5 GB / 5000 ECPU/s ceilings; queue-less and fabric-less runs |
| `atlas.tftest.hcl` | M0 tier, Atlas region, `REPLICASET`, the SCRAM user, explicit IPv4/IPv6 CIDRs; an empty ledger plans no Atlas module |
| `aurora.tftest.hcl` | Aurora Serverless v2 cluster shape and endpoints; an empty ledger plans no Aurora module |

These assertions are the executable version of the [fabric contracts](../concepts/fabrics.md). When a contract changes, change the corresponding test with it.

## What to run before opening a PR

```sh
cd iac/infra
make fmt init validate test
```

That ladder is the whole local gate: there are no plane verbs in this directory, and plane verification happens driver-side once the Orbit wiring lands.

## Next Steps

- **[Make Commands](../reference/make.md)** — every target used above
- **[Fabrics](../concepts/fabrics.md)** — the contracts the tests assert
