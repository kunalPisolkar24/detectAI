# Observability Documentation

Welcome to the DetectAI observability documentation. This guide covers how New Relic dashboards and alerts are defined as code, deployed, and — most importantly — how to read them.

## New to the Observability?

Start here:

1. **[Quick Start](getting-started/quickstart.md)** — deploy every board and alert from a fresh checkout
2. **[Architecture](concepts/architecture.md)** — how telemetry reaches New Relic and what Terraform creates
3. **[Web Dashboard](services/web.md)** — a tour through one board, page by page

## Documentation by Topic

### Getting Started

| Document | What You'll Learn | When to Read |
|----------|-------------------|--------------|
| [Quick Start](getting-started/quickstart.md) | Deploy boards + alerts for the first time | First deployment, new machine |
| [Configuration](getting-started/configuration.md) | `.env` keys, credential precedence, state planes | Setting up credentials |

### Concepts

| Document | What You'll Learn | When to Read |
|----------|-------------------|--------------|
| [Architecture](concepts/architecture.md) | Data flow, Terraform structure, alert anatomy | Understanding the system |

### Runbooks

| Document | What You'll Learn | When to Read |
|----------|-------------------|--------------|
| [Recovering from duplicated dashboards](runbooks/recover-duplicate-dashboards.md) | The plan-says-add-while-boards-exist incident, and the ordered recovery | Boards or policies appear twice |

### Dashboards — one page per board

| Dashboard | What You'll Learn | When to Read |
|-----------|-------------------|--------------|
| [Overview](services/overview.md) | Golden signals across every service on one page | "Is anything down?" |
| [Datastores](services/datastores.md) | Datastore latency and the collector pipeline | Everything looks slow |
| [Web](services/web.md) | `apps/web` charts and alerts | Something looks off in the app |
| [Payment webhook](services/payment-webhook.md) | Paddle webhook health and SQS publishing | Webhook or broker problems |
| [Workers](services/workers.md) | Go payments consumer batch and ingest health | Batches fail or messages stop ingesting |
| [Inference](services/inference.md) | The AI model-serving service | AI answers are slow or failing |
| [Document Parser](services/document-parser.md) | Upload and extraction pipeline | Uploads fail or extraction lags |
| [Chats](services/chats.md) | ConnectRPC chat service and its cache/datastore signals | RPC error share spikes or logs fill with errors |
| [Scheduler](services/scheduler.md) | Scheduled maintenance jobs and their work counters | A job fails, stops running, or payment events orphan |
| [Users](services/users.md) | ConnectRPC identity, session, payments and facade service | Login/auth failures, Postgres or Redis faults, or payment events orphan |

## Project Structure

```
observability/             the stack root (this component)
├── Makefile            make targets: offline tests + env bootstrap (terraform ones -chdir into terraform/); publishing runs in the Orbit TUI
├── envs/               .env values file (template in .env.example)
├── docs/               this documentation
└── terraform/          the Terraform root
    ├── main.tf         wiring only: the two layers below
    ├── dashboards/     board layer — one wiring file per board
    ├── alerts/         alert layer — policies, conditions, email routing
    ├── modules/        building blocks: dashboard + alert-condition
    └── tests/          mocked terraform tests (no key, no network)
```

## Quick Reference

```bash
# Offline — no key, no network needed
make env && make fmt init validate test
```

Publishing to New Relic runs in the Orbit TUI from the repo root (plane
`floci`, component `observability`): check validates `envs/.env` and resolves
the account live, plan/apply publish (apply is duplicate-guarded and audited),
and the state popup covers backup/restore/recover plus session upkeep scoped
to this stack.

```bash
make -C tools/orbit run
```

## Related Files

- **Entry point**: [`../README.md`](../README.md) — what this component is
- **CI gate**: [`../../../.github/workflows/observability.yaml`](../../../.github/workflows/observability.yaml) — runs the offline checks
