---
name: iac-infra
description: DetectAI's IaC infra fabrics — the Terraform ledgers/modules and Docker twins for queues, cache, MongoDB, and Postgres under iac/infra, planned onto Floci or AWS through Orbit. Use when working anywhere in that tree — adding or changing a fabric ledger entry or module, plane values in envs/.env, Floci-vs-AWS differences, local Docker twins, mocked fabric tests, or endpoint outputs consumed by services. For per-service config seeding use iac-config; for New Relic boards and alerts use iac-observability; for orbit.yaml or CLI verbs use orbit.
---

# IaC Infra — shared fabrics as ledgers

Four driver-supplied ledgers plan onto Floci or AWS as count-gated Terraform modules; Docker twins stand in locally. Shape is declared in `orbit.yaml` + `variables.tf`; placement and credentials live in gitignored `envs/.env`.

## Invariants

- One stack (`infra`), one offline gate. `make fmt init validate test` validates all four fabrics together in `iac/infra/terraform`.
- Empty ledger = `count` 0 = module absent. A run needs at least one non-empty ledger. Removing an applied entry plans a destroy.
- Atlas is AWS-plane only. The driver sends an empty Atlas map on Floci: no emulator, no MongoDB Cloud calls, no Atlas keys required there.
- Queue redrive targets are terminal. A `dlq` must name a queue in the same ledger and requires `max_receive_count` 1–1000; no DLQ chains, no self-redrive.
- Pins are validated, not conventions: FIFO queues, Redis-only cache, `M0` Atlas, `aurora-postgresql` only. Widening one means changing the `orbit.yaml` schema, `variables.tf` validation, and the mocked test together.
- Every module emits a plan-time `fabric` output. It is the contract surface the mocked tests assert.
- Docker twins are stand-ins, not the plane. The Terraform root never touches `docker/`; known gaps per fabric are listed in the fabric reference.
- Live verbs run through Orbit only. The backend is partial S3 composed by the driver — a bare plane `init` is invalid.

## Map

```text
iac/infra/
├── envs/.env                 gitignored plane values (from .env.example)
├── terraform/
│   ├── main.tf               modules/queues, elasticache, atlas, aurora (count-gated)
│   ├── variables.tf          ledger + plane-value variables, validation laws
│   └── tests/                one mocked contract test per fabric
├── docker/                   twins: elasticmq / mongo / redis / postgres
├── Makefile                  offline gate only: env, fmt, init, validate, test
└── docs/                     canonical docs for this root
(repo-root orbit.yaml — infra layer: 1 stack, components db/cache/queue/mongo)
```

## References

| Question | File |
|---|---|
| Where does a fabric declaration or module change belong? Who consumes each output? | [ledgers-and-modules](references/ledgers-and-modules.md) |
| Which ledger fields, env keys, and validation rules apply? How does the plane switch work? | [planes-and-values](references/planes-and-values.md) |
| What is the SQS FIFO/DLQ contract, its twin gaps, its consumers? | [queues](references/queues.md) |
| What is the ElastiCache Redis contract, its twin gaps, its consumers? | [cache](references/cache.md) |
| What is the Atlas contract, why AWS-only, its twin gap, its consumer? | [mongo](references/mongo.md) |
| What is the Aurora Postgres contract, its twin, its consumer? | [postgres](references/postgres.md) |
| How do the Docker twins run, compose into services, and differ from the plane? | [docker-twins](references/docker-twins.md) |
| What does the offline gate run? What must change alongside a shape change? | [testing](references/testing.md) |
| How do I run, verify a driver plan, troubleshoot, clean up? | [operations](references/operations.md) |

## Guardrails

- Commit templates only. Never commit a real `envs/.env` or `docker/*/.env` value.
- Change a fabric by changing its ledger entry, module, and test. Never hand-create matching resources on a plane.
- Secrets and placement (subnet/security-group IDs, master credentials, Atlas keys/CIDRs) are plane values — never hardcode them in the ledger or modules.
- Atlas on the AWS plane is real MongoDB Cloud. Review every plan that includes it.
- `iac/infra` owns fabric shape and endpoints only. Service keys/boot semantics stay in each service's skill; the manifest and CLI mechanics stay in the `orbit` skill.

## Verification

- From `iac/infra/`: `make env` once, then `make fmt init validate test` before handoff. No plane, credentials, or network.
- Live plane changes: Orbit `check`/`plan`/`apply` per the `orbit` skill. Read the printed plan before it applies.

## Depth, in canonical docs

Code wins over `iac/infra/docs/` on conflict.

| Need | Go to |
|---|---|
| Fabric concepts and diagrams | `iac/infra/docs/concepts/fabrics.md`, `concepts/architecture.md` |
| Docker twin concepts | `iac/infra/docs/concepts/docker-twins.md` |
| Quickstart, every env key | `iac/infra/docs/getting-started/quickstart.md`, `getting-started/configuration.md` |
| Testing guide, Terraform and make reference | `iac/infra/docs/guides/testing.md`, `docs/reference/terraform.md`, `docs/reference/make.md` |
| Manifest, planes at the driver level, CLI verbs, state | the `orbit` skill |
| Queue/cache contracts behind the ledgers | `services/payment-webhook/specification/messaging.md`, `services/chats/specification/references/cache.md` |
| A consumer's keys and boot semantics | that service's skill |
