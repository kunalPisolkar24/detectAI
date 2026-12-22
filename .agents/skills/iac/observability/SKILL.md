---
name: iac-observability
description: DetectAI's IaC observability — New Relic EU dashboards and alerts as code under iac/observability, plus how telemetry reaches them. Use when working anywhere in that tree — adding or changing a board template or alert condition, NRQL/layout rules, twin parity, the telemetry pipeline and its labels, publishing to New Relic, or the mocked dashboard/policy tests. For fabric provisioning use iac-infra; for per-service config seeding use iac-config; for orbit.yaml or CLI verbs use orbit; for a service's own instrumentation use that service's skill.
---

# IaC Observability — New Relic boards and alerts as code

18 boards (10 prod + 8 dev twins), 9 alert policies with 19 conditions, and one email workflow, published to New Relic **EU**. Pure New Relic: no AWS provider in this root.

## Invariants

- Every board template exists as a prod/dev twin pair, panel-for-panel. `make test` fails on drift. Exceptions: `overview` and `datastores` are prod-only.
- Every NRQL query and alert filters `deployment.environment`; boards also filter `service.name` and carry `"accountId": "${account_id}"`. Load-rig (`loadtest`) data reaches NR but no board or alert reads it — rig runs never page.
- Alert windowing is shared and fixed in the module (60s, `event_flow`, 120s delay). Vary only query and thresholds per condition.
- `NEW_RELIC_API_KEY` must be a **User** key (`NRAK-...`). The ingest license key is rejected; `check` fails pre-plan on a key from the wrong account.
- Never apply an "N to add" plan while boards are live — that duplicates the plane. Restore or import the state ledger first; never bypass the plan-guard.
- A widget is only as real as its telemetry: confirm the span/metric/log attribute actually flows before charting it.
- Live publishes run through Orbit only. The offline gate (`make fmt init validate test`) is exactly what CI runs.

## Map

```text
iac/observability/
├── envs/.env                 NEW_RELIC_API_KEY (User NRAK- key)
├── terraform/
│   ├── dashboards/           <name>.tf wiring + <name>/{prod,dev}.tftpl templates
│   ├── alerts/               shared.tf policies, <area>.tf conditions, notifications.tf
│   ├── modules/              dashboard / alert-condition
│   └── tests/                dashboards.tftest.hcl, policies.tftest.hcl
├── Makefile                  offline gate only; live verbs run through Orbit
└── docs/                     canonical docs, per-board tours, runbooks
```

## References

| Question | File |
|---|---|
| Where does a new board or alert belong? | [architecture](references/architecture.md) |
| How do I add or change a dashboard without breaking twin parity? | [dashboards](references/dashboards.md) |
| How do policies, conditions, thresholds, and email routing work? | [alerts](references/alerts.md) |
| How does telemetry reach NR EU? Who stamps which labels? | [telemetry-pipeline](references/telemetry-pipeline.md) |
| How do I publish, and what do I do when the plan says "N to add"? | [publishing](references/publishing.md) |
| What do the mocked tests assert, and what fails on drift? | [testing](references/testing.md) |

## Guardrails

- Edit **both** templates of a board. A deliberate prod/dev deviation needs a new test assertion documenting it.
- Never commit a real `envs/.env` value — only `.env.example` enters git.
- Never hand-run Terraform against the plane; the driver composes the backend.
- No edits reaching into `iac/infra` or service code from this root. Dashboards end at the NRQL contracts; instrumentation changes belong to the owning service's skill.
- Never print a key. The license key belongs in service runtime env, never in this root's committed files.

## Verification

- From `iac/observability/`: `make env` once, then `make fmt init validate test` before handoff — this is the CI gate.
- Publishing: Orbit `check` → `plan` → `apply` for the `observability` stack per [publishing](references/publishing.md). Read the plan before applying.

## Depth, in canonical docs

Code wins over `iac/observability/docs/` on conflict.

| Need | Go to |
|---|---|
| Quickstart, configuration, architecture | `iac/observability/docs/getting-started/quickstart.md`, `getting-started/configuration.md`, `concepts/architecture.md` |
| Per-board tours | `iac/observability/docs/services/<name>.md` |
| Duplicate-dashboard recovery runbook | `iac/observability/docs/runbooks/recover-duplicate-dashboards.md` |
| Manifest, CLI verbs, state recovery mechanics | the `orbit` skill |
| A service's instrument names and emission | that service's skill |
