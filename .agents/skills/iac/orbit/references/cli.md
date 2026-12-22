# CLI: verbs, planes, plans, receipts

Use this file to run Orbit. Invocation uses the wrapper the repo documents at the time of use (root `Makefile` targets that drive the CLI, or the `orbit` command they resolve to) — run from the repo root so `orbit.yaml` resolves. This skill prescribes verb/flag usage, not a source path for the driver.

## Verbs

```sh
orbit check   --plane floci|aws|dev [stack…]
orbit plan    --plane floci|aws|dev [stack…]
orbit apply   --plane floci|aws|dev [--yes] [stack…]
orbit destroy --plane floci|aws|dev [--yes] [stack…]
```

The TUI drives the same verbs. `--plane` defaults to floci. `check` validates values files, previews the plane, and resolves lane-specific facts (e.g. the New Relic account) before any plan — run it first.

| Lane | Stack(s) | Notes |
|---|---|---|
| Infra fabrics | `infra` | Floci apply auto-approves; AWS confirms interactively. Floci must be up (`make floci-up` from repo root; driver probes `/_localstack/health`, 2s timeout) |
| Config seeding | `chats document-parser inference payment-webhook users scheduler workers` | then `verify` per stack: fingerprints only, exits 1 on drift |
| Observability | `observability` | always requires `--yes` after plan review; never apply an "N to add" plan while boards are live (see `iac-observability` `publishing.md`) |
| Deployment | service components | `dev` plane; composes services with infra outputs wired in |

Root `Makefile` wrappers exist for the secrets lane (apply all seven stacks; plane from `ENV`). Prefer a documented wrapper over hand-typing long stack lists.

## Reading a plan

- Ledger/component removals plan as destroys. Empty maps gate modules off; absent Atlas on floci is by design, not shrinkage.
- New state bucket/seeder role creation is on-demand at first run — expected in an early plan, absent later.
- Secret values never print: receipts carry lengths and fingerprints only. A receipt showing a raw secret is a defect — stop and report, do not copy it anywhere.
- "N to add" on observability while boards exist = lost ledger. Stop; follow `state.md`.

## Rules

- Never substitute bare `terraform init/plan/apply/destroy` on a plane. The backend is partial S3 composed by the driver; a bare init produces an invalid or state-splitting run.
- Never edit a plane by hand to match the manifest. Fix the declaration, re-plan.
- `destroy` removes plane resources for the named stacks only; without `--purge-state` it keeps the state bucket, ledger, and seeder role (`--purge-state` removes state and bucket; `--drop-seeder` removes the role). Docker twins are removed with compose locally (see `iac-infra` `operations.md`).
- AWS runs ride the stack's `<project>-<stack>-seeder` role (MFA-gated, session cached). A credential prompt is expected behavior, not a failure.
