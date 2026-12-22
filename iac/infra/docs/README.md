# Infra Documentation

Welcome to the infra documentation. This guide covers how a driver-supplied fabric map becomes live infrastructure — and how to run the local Docker twins, configure the values file, and verify a change safely.

**The stack in one sentence:** this Terraform root takes four optional ledger maps from a driver (queues, cache, Atlas, Aurora), plans each non-empty fabric onto Floci or real AWS, and exposes endpoint-agnostic connections to the services. There is no committed declaration and no plane verb in this directory — `envs/.env` holds the plane values, and the offline gate (fmt/init/validate/test) is the local check.

## New to infra?

Start here:

1. **[Quick Start](getting-started/quickstart.md)** — run the offline gate
2. **[Architecture](concepts/architecture.md)** — how one driver run becomes a governed change
3. **[Fabrics](concepts/fabrics.md)** — the four fabrics and the contracts they carry

## Documentation by Topic

### Getting Started

| Document | What You'll Learn | When to Read |
|----------|-------------------|--------------|
| [Quick Start](getting-started/quickstart.md) | env file, offline gate | First run, new machine |
| [Configuration](getting-started/configuration.md) | The ledgers, every values-file key, the plane flick | Changing a fabric map or a key |

### Concepts

| Document | What You'll Learn | When to Read |
|----------|-------------------|--------------|
| [Architecture](concepts/architecture.md) | Component map, verb lifecycle, state and carrier | Understanding the system |
| [Fabrics](concepts/fabrics.md) | Queues, cache, Atlas, Aurora: resources, flows, contracts | Changing a fabric or debugging one |
| [Docker Twins](concepts/docker-twins.md) | Local ElasticMQ, MongoDB and Redis stand-ins | Running services without a cloud plane |

### Guides

| Guide | What You'll Learn | When to Read |
|-------|-------------------|--------------|
| [Testing](guides/testing.md) | Offline gate, mocked contract tests | Verifying a change |

### Reference

| Document | What You'll Learn | When to Read |
|----------|-------------------|--------------|
| [Make Commands](reference/make.md) | Every target with its purpose and plane switch | Any command-line work |
| [Terraform Layout](reference/terraform.md) | Modules, inputs, outputs, providers, validation | Reading or editing the `.tf` files |

## The stack at a glance

```mermaid
graph LR
    START(["start: driver run"]) --> DECLS["driver-supplied<br/>ledger maps"]
    START --> VALS["envs/.env<br/>plane values"]

    subgraph DRIVE["governed path"]
        CHECK["validate values for<br/>the supplied fabrics"] --> ROOT["terraform root<br/>four count-gated modules"]
    end

    DECLS --> CHECK
    VALS --> CHECK
    ROOT --> FAB["queues · cache · atlas · aurora"]
    FAB --> OUT["fabric outputs<br/>URLs · URIs · shapes"]
    OUT --> END(["end: exit code + outputs"])

    PLANE["PLANE=floci / aws"] -.->|"state plane + endpoints"| DRIVE
    TWINS["docker twins<br/>local dev only"] -.->|"stand in for the fabrics"| FAB
```

The Docker twins never sit on the governed path: they are plain compose stacks for local runs. Everything that writes a plane goes through the driver (Orbit wiring pending).

## Project Structure

```
infra/
├── envs/.env           the values file (gitignored; .env.example is the template)
├── terraform/          the root the driver feeds
│   ├── main.tf               the four count-gated module calls
│   ├── providers.tf          AWS + aliased Atlas provider, emulator switching
│   ├── variables.tf          inputs, validation, defaults
│   ├── outputs.tf            the contract surface handed back to callers
│   ├── modules/queues/       SQS fabric
│   ├── modules/elasticache/  shared Redis fabric
│   ├── modules/atlas/        MongoDB Atlas Free fabric
│   ├── modules/aurora/       Aurora PostgreSQL Serverless v2 fabric
│   └── tests/                mocked contract tests, one file per fabric
├── docker/             the local twins: elasticmq, mongo, redis
├── Makefile            the offline gate: env, fmt, init, validate, test
└── docs/               this documentation
```

## Quick Reference

```bash
cd iac/infra
make env                       # create envs/.env from the example, never overwrites
make fmt init validate test    # offline gate: no plane, no credentials
make -C ../.. floci-up         # emulator on :4566 (repo root target)
```

`make help` lists the raw targets; [Make Commands](reference/make.md) is the annotated version.
