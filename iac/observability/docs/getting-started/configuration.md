# Configuration

This document explains how `observability` is configured: the `.env` file, what each key feeds, and how the Terraform state plane is chosen.

## The env file

All credentials and plane settings live in `envs/.env` (gitignored). `make env` creates it from `envs/.env.example`; the four keys are:

| Key | Required | Default | Feeds |
|-----|----------|---------|-------|
| `NEW_RELIC_API_KEY` | yes | none | The Terraform variable — a **User API key** (`NRAK-...`), never the ingest license key |
| `NEW_RELIC_ACCOUNT_ID` | no | `123456` (mock) | The account the boards and policies are created in — replace with your real account ID for live runs |
| `NEW_RELIC_REGION` | no | `EU` | The New Relic datacenter (`one.eu.newrelic.com`) |
| `AWS_REGION` | no | `ap-southeast-2` | Kept in the template for compatibility; Orbit takes the state bucket's region from the manifest default (`ap-southeast-2`), not from this file — not New Relic's region either way |

> **Tip**: the Orbit TUI's check action validates this file, previews the plane selection, and resolves the account live — without touching any resource.

## Which state plane am I on?

Publishing from this root is **Floci-only** by convention — plane runs use the TUI's default `floci` plane; the stack never publishes through the real AWS plane. The state bucket lives inside the local emulator, so a `make floci-clean`, a container recreation or a purge-state teardown wipes it; when that happens the next plan reports *"N to add"* although the boards exist on New Relic — and Orbit's apply refuses to run from that state. Follow the [duplicated-dashboards recovery runbook](../runbooks/recover-duplicate-dashboards.md).

```mermaid
graph TB
    START(["start"]) --> B{"aws plane picked<br/>in the TUI?"}
    B -->|no — floci by default| F["Floci plane<br/>bucket detectai-observability-tfstate-000000000000<br/>missing bucket self-heals<br/>apply asks to confirm"]
    B -->|yes| R["Real AWS plane<br/>bucket detectai-observability-tfstate-<account><br/>missing bucket created versioned<br/>apply asks to confirm"]
    F --> S["State key<br/>observability/floci/terraform.tfstate"]
    R --> S2["State key<br/>observability/terraform.tfstate"]
    S --> END(["end"])
    S2 --> END
```

| | Floci (emulator) | Real AWS |
|---|---|---|
| Selector | the TUI's default `floci` plane | the `aws` plane in the TUI |
| State bucket | derived (`...-000000000000`), self-heals if missing | derived (`...-<your account>`), created *versioned* if missing |
| Apply | asks to confirm | asks to confirm |

## Credential precedence

- **`AWS_REGION`**: kept in the template, but Orbit does not read it for this stack — the state bucket's region is the manifest default (`ap-southeast-2`).
- **New Relic credentials**: a shell export of `NEW_RELIC_API_KEY` is honoured over the file by the preflight check; the Terraform variables come from `envs/.env`, so keep the two consistent.
- **Two different regions**: the manifest default region is where Terraform state lives; `NEW_RELIC_REGION` is the New Relic datacenter. Same word, unrelated things.

## Who reads this file

Orbit is the only brain: the observability stack in the repo-root `orbit.yaml` points at `envs/.env`, the preflight rejects a non-user API key and resolves the account name over GraphQL to catch a key from the wrong account, and every live Terraform command runs through Orbit's engine with the plan guard and board audit built in.

## Also relevant

- `envs/.env.example` — the committed shape of the values file; `make env` copies it to `envs/.env`.
- CI runs the same offline gate as `make fmt init validate test` — see [.github/workflows/observability.yaml](../../../../.github/workflows/observability.yaml).
