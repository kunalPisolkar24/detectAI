# Quick Start

This guide deploys every New Relic dashboard and alert from a fresh checkout. It takes about ten minutes; most of it is Terraform.

## Prerequisites

- **Terraform 1.9+** — `terraform -version`
- **Orbit** (install: `go install github.com/kunalPisolkar24/orbit/cmd/orbit@v0.1.0`; run `orbit` from the repo root) — it drives every live command; publishing happens in its TUI from the repo root
- **A New Relic User API key** (`NRAK-...`) — from New Relic under *API keys*. The ingest license key that apps send telemetry with is a different credential and will be rejected
- **Floci running** (`make floci-up` in the repo root) — only if you apply against the emulator plane

## Step 1: Create the env file

```bash
cd iac/observability
make env
```

This copies `envs/.env.example` to `envs/.env` (it never overwrites an existing file). Edit `envs/.env` and put a real key in it:

```bash
NEW_RELIC_API_KEY=NRAK-...
```

Every key in that file is explained in [configuration](configuration.md).

## Step 2: Run the offline gate

```bash
make fmt init validate test
```

All four targets are local: formatting, validation, and the mocked Terraform tests — no key and no network needed. CI runs exactly this on every pull request.

## Step 3: Open Orbit and check your credentials

From the repo root:

```bash
orbit
```

In the TUI, pick plane `floci` and the `observability` component, then run **check**. Orbit validates `envs/.env` (the key must be a user `NRAK-...` key), resolves the account name over New Relic's GraphQL, and the state popup reports the state ledger plus available snapshots. A valid-looking key from the wrong account fails here instead of poisoning a plan. On real AWS, Orbit rides the stack's seeder role (`detectai-observability-seeder`, created on demand) so commands never use your personal keys to write state.

## Step 4: Plan and apply

In the same TUI session, run **plan**, read it, then **apply** (Orbit asks you to confirm). Apply plans to a saved plan file, refuses to proceed if that plan would duplicate a board that is already live, applies the saved plan, and audits the boards afterwards.

> **Tip**: The first run creates the plane's state bucket on demand. The plane follows the TUI's plane picker (`floci` by default; `aws` rides the real plane, which this stack does not use by convention). Floci forgets its S3 contents on restart, so a later plan restores the ledger from a local snapshot automatically (a `note:` line) and a successful apply writes a fresh one; the state popup shows what is available. Recovering without a snapshot: the state popup's **recover** action.

## What you just published

```mermaid
graph LR
    START(["start"]) --> A["apply in the Orbit TUI"]
    A --> B["14 boards<br/>8 prod + 6 dev twins"]
    A --> C["7 alert policies<br/>16 conditions"]
    A --> D["1 email workflow<br/>all policies to one inbox"]
    B --> END(["live at one.eu.newrelic.com"])
    C --> END
    D --> END
```

Open `one.eu.newrelic.com` — every board named `detectai-...` is now live. Next, read [the architecture](../concepts/architecture.md) to see where the data comes from, then tour a board in [the web dashboard](../services/web.md).

## Tear it down

Run **destroy** for the `observability` component in the Orbit TUI (it asks you to confirm). It removes every board, policy, and workflow this root published; the destroy options add teardown tails — purge the state bucket and local snapshots, drop the carrier role. Everything comes back with the next apply.
