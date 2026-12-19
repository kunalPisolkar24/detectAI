# Infrastructure

Workers owns almost no provisioning: one compose stack for local runs, env templates, and pointers to the IaC that owns its queue. The app never creates queues, sets visibility/redrive/dedup, or provisions Lambda resources.

## What lives here

| Path | Role |
|------|------|
| `infra/compose/compose.yml` | the workers container only (below) |
| `infra/environments/.env.example` | env template; `make env` copies it to `.env` |
| `infra/environments/.env` | local values (gitignored); also the Orbit `values` file for `workers-secrets` — see [Secrets](secrets.md) |

## The compose stack

```yaml
services:
  workers:
    image: detectai-workers:latest
    build: {context: ../.., dockerfile: Dockerfile}
    env_file: ../environments/.env
    ports: ["${PORT:-8096}:${PORT:-8096}"]
    healthcheck: CMD /app/healthcheck   # GET /api/v1/ready, 30s/3s/3
    stop_grace_period: 15s
    deploy.resources.limits: {cpus: "0.25", memory: 128M}   # plus GOMEMLIMIT=96MiB
    extra_hosts: [host.docker.internal:host-gateway]
```

Driven by `make docker-build` / `make docker-up` / `make docker-down` ([Make Commands](../reference/make.md)). No queue emulator and no users service inside this file — both are reached over `host.docker.internal`. Orbit's `deployment` component `workers` composes this same file and injects `PAYMENTS_QUEUE_URL` from the infra fabric's `queue_urls` output (item `payment_events.fifo`, optional), with `depends_on: [users]`.

## Local stack order

```mermaid
graph LR
    START(["start: local run"]) --> MQ["ElasticMQ twin<br/>iac/infra/docker/elasticmq :9324"]
    START --> USERS["users :8090"]
    MQ --> READY["workers boots<br/>probes answer regardless"]
    USERS --> READY
    READY --> POLL["poller receives + ingests"]
    POLL --> END(["end: acked or redelivered"])
```

Workers itself has no compose `depends_on`: the poller tolerates both downstreams being absent (receive errors back off 2 s; ingest errors stay queued).

## Queue provisioning (IaC-owned)

`payment_events.fifo` + `payment_events_dlq.fifo` are declared in repo-root `orbit.yaml` (infra stack, component with `provides: [queue_urls]`, `max_receive_count: 5`) and realised by `iac/infra/terraform/modules/queues` (driver-built ledger). Shape: FIFO, content-based dedup off (producers set the dedup id), visibility timeout 300 s, retention 14 days, redrive main → DLQ after 5 receives. The local ElasticMQ twin (`iac/infra/docker/elasticmq/elasticmq.conf`, emulator UI :3001) mirrors this shape in-memory — `down`/up drops every held message. Queue contract: [Queue and Users Contract](../reference/queue-and-users-contract.md).

Lambda/ECR/event-source-mapping provisioning is intentionally outside this service and is not declared in `iac/` today; the image is built from this service's `Dockerfile` (amd64, distroless, entrypoint `/app/workers` — Lambda mode engages on `AWS_LAMBDA_RUNTIME_API` alone).

## See also

- [Quick Start](../getting-started/quickstart.md) · [Configuration](../getting-started/configuration.md) · [Secrets](secrets.md)
