---
name: orbit
description: DetectAI's Orbit usage — editing the repo-root orbit.yaml manifest and running the Orbit CLI/TUI against Floci, AWS, and dev planes for the infra, secrets, deployment, and observability stacks. Use when declaring or changing stacks, components, inject rules, or policies in orbit.yaml, running check/plan/apply/destroy/state commands, or recovering stack state. The driver implementation lives in the external Orbit repo and is not documented here — this skill covers the manifest and the CLI as a black box only. For fabric/module shapes use iac-infra or iac-config; for boards, alerts, and publishing specifics use iac-observability.
---

# Orbit — manifest and CLI usage

Repo-root `orbit.yaml` is the declaration. The CLI plans and applies it per plane. Implementation is external — never guess internals from paths; what is not in the manifest, CLI output, or a root's docs is out of scope.

## Invariants

- Live verbs run through the CLI/TUI only. Never hand-run `terraform init/apply/destroy` against a plane — the driver composes the partial S3 backend per stack; a bare plane `init` is invalid.
- Plane is per verb (`--plane floci|aws|dev`), default floci. The driver picks the plane by whether it supplies an emulator endpoint.
- Read every plan before applying. Floci apply auto-approves; AWS apply confirms interactively; the observability stack always requires `--yes`.
- Receipts never print secret values — lengths and fingerprints only.
- Real-AWS verbs ride the stack's `<project>-<stack>-seeder` role, created on demand, MFA-gated, session cached. State buckets are likewise created on demand. No bootstrap step exists in any IaC root.
- `orbit.yaml` is in this repo; the driver code is not. Document and rely on the CLI surface only.
- The `orbit` binary is external. If it is not found on `PATH`, install it with `go install github.com/kunalPisolkar24/orbit/cmd/orbit@v0.1.0` (requires `~/go/bin` on `PATH`); never build or run the driver from a source path inside this repo.

## Map

```text
orbit.yaml (repo root)
├── defaults        region, state_bucket policy, injects (TF_VAR_aws_region, TF_VAR_service_slug)
├── planes          floci (endpoint http://localhost:4566) / aws / dev
├── policies        state_bucket, infra_fabric, service_secrets (IAM statements)
├── schema          resource types → tf_module / tf_var / attribute constraints
└── layers
    ├── infra         stack: infra — components db / cache / queue / mongo
    ├── secrets       stacks: chats … workers (7, one per service)
    ├── deployment    planes: [dev] — service components consuming infra outputs
    └── observability stack: observability
```

## References

| Question | File |
|---|---|
| What does each `orbit.yaml` section, stack, component, and inject rule mean? | [manifest](references/manifest.md) |
| How do I run check/plan/apply/destroy? What do plans and receipts show? | [cli](references/cli.md) |
| Where is state, and how do I recover a lost ledger? | [state](references/state.md) |

## Guardrails

- Edit declarations in `orbit.yaml`; never hand-create matching resources on a plane.
- A shape-rule change touches three places together: `schema.resources` attribute constraints, `variables.tf` validation in the owning root, and that root's mocked test.
- Never commit values from any `envs/.env` or service `.env` file. The manifest points at files; it holds no secret values.
- If CLI behavior contradicts this skill, the CLI output and the owning root's code win — fix this skill, do not work around the driver by hand.
- Do not document, import, or imitate driver internals here. Internal behavior questions go to the external Orbit repo.

## Verification

- `check` for the affected lane/plane before `plan` (see [cli](references/cli.md)).
- Root offline gates stay green per root: `make fmt init validate test` in `iac/infra`, `iac/observability`, `iac/config` as touched.

## Depth, in canonical docs

| Need | Go to |
|---|---|
| The manifest itself | repo-root `orbit.yaml` |
| Fabric shapes, ledgers, values | the `iac-infra` skill |
| Seeding mechanism | the `iac-config` skill |
| Boards, alerts, publishing, recovery runbook | the `iac-observability` skill |
| Root make targets that wrap the CLI | repo-root `Makefile` |
