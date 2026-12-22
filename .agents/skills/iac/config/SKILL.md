---
name: iac-config
description: DetectAI's IaC config seeding — the single Terraform root under iac/config instantiated once per service stack in orbit.yaml to seed Secrets Manager blobs and SSM parameters. Use when changing the seeding mechanism, the blob-vs-SSM split rules, stack instantiation, recovery-window plane behavior, or its mocked plane test. For a service's own keys, lengths, and boot fail-fast rules use that service's skill; for fabric provisioning use iac-infra; for orbit.yaml mechanics or CLI verbs use orbit.
---

# IaC Config — per-service config planes as code

One root, instantiated once per service stack. It seeds runtime configuration onto AWS; the driver supplies every value. There is no values file in `iac/config/`.

## Invariants

- Two planes, disjoint: a key lives in the secret blob **or** in SSM parameters, never both.
- Every name derives from `var.service_slug` (lowercase digits/hyphens): blob at `detectai/<service_slug>/secrets`, parameters under `/detectai/<service_slug>/<KEY>`.
- Values are driver-supplied per stack from the service's own `services/<service>/infra/environments/.env`. This root declares no service's keys.
- Plane by `emulator_endpoint`: non-empty = emulator (Floci/LocalStack), empty/null = real AWS. `secret_recovery_window` is `0` on the emulator plane, 7–30 days on AWS — the only legal values.
- Blast radius is every service: a shape change here lands on all seven stacks at once. The mocked test is the contract; change it alongside any shape change.
- Live verbs run through Orbit only. The backend is partial S3 composed by the driver — a bare `init` against a plane is invalid.

## Map

```text
iac/config/
├── terraform/      main.tf (blob + SSM), variables.tf, outputs.tf, providers.tf, versions.tf
│   └── tests/      plane.tftest.hcl (mocked, plan-time only)
├── Makefile        offline gate only: fmt, init, validate, test
└── README.md       root overview
(repo-root orbit.yaml — secrets layer: stacks chats, document-parser, inference,
 payment-webhook, users, scheduler, workers; each values→ that service's .env)
```

## References

| Question | File |
|---|---|
| How does seeding work — planes, inputs, outputs, values flow, gate? | [seeding](references/seeding.md) |

## Guardrails

- Never commit a real secret value. Values live in per-service `infra/environments/.env` files or the shell only.
- Add or move a key by editing that service's declaration in `orbit.yaml` (its `secrets_blob`/`ssm_parameters` components), never by hardcoding keys in this root.
- A key's plane, length floor, and boot fail-fast semantics belong to the owning service's skill.
- Never run a bare `terraform init`/`apply` against a plane from this root.

## Verification

- From `iac/config/`: `make fmt init validate test` before handoff. Offline, no credentials.
- Live seeding: Orbit `check` → `plan` → `apply` → `verify` per stack (see [seeding](references/seeding.md) and the `orbit` skill).

## Depth, in canonical docs

Code wins over `iac/config/README.md` on conflict.

| Need | Go to |
|---|---|
| Root overview, inputs/outputs table | `iac/config/README.md` |
| Stack declarations, inject rules, CLI verbs, state | the `orbit` skill |
| A service's keys and boot semantics | that service's skill |
