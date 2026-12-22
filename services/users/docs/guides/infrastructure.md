# Infrastructure

Users owns its container stack and env templates; the datastores it points at are shared twins owned by `iac/infra/docker/` (Postgres, Redis, and — for the downstream load rig only — Mongo). Nothing in the service provisions Postgres, Redis, or AWS resources: boot only connects.

## What lives here

| Path | Role |
|------|------|
| `infra/compose/compose.yml` | the users container (below) |
| `infra/compose/compose.ci.yml` | CI image override (`kunalpisolkar/detect-ai-users:ci`, `pull_policy: never`) |
| `infra/compose/compose.load.yml` + `compose.k6.yml` + `compose.load.downstream.yml` | k6 load rigs ([Testing](testing.md)) |
| `infra/environments/.env.example` / `.env.load.example` | env templates; `make env` / `make load-env` copy them |
| `infra/environments/.env` | local values (gitignored); also the Orbit `values` file for `users-secrets` — see [Secrets](secrets.md) |

## The compose stack

```yaml
services:
  users:
    image: detectai-users:latest
    build: {context: ../.., dockerfile: Dockerfile}
    env_file: ../environments/.env
    environment:        # overrides win over env_file
      PORT: "8090"
      DATABASE_URL: "postgresql://users:…@host.docker.internal:5432/users_db?sslmode=disable"
      REDIS_ENDPOINT: "redis://host.docker.internal:6379"
    ports: ["${PORT:-8090}:8090"]
    healthcheck: CMD /app/healthcheck   # GET /api/v1/ready, 30s/3s/3, start 10s
    restart: unless-stopped
    stop_grace_period: 15s
    deploy.resources.limits: {cpus: "0.50", memory: 256M}
```

Driven by `make up` / `make down` / `make logs` / `make ps` ([Make Commands](../reference/make.md)); `make up` = `db-up` + `cache-up` + `migrate-up`, then compose detached. The compose file hard-references `../environments/.env`, so `make env` comes first (the `COMPOSE` make variable falls back to the `.example` for its CLI `--env-file`, but the service `env_file` still requires the real file). Orbit's `deployment` component `users` composes this same file and injects `DATABASE_URL` / `REDIS_ENDPOINT` from the infra fabric outputs (`db_connection_urls` item `detectai-dev-users`, `cache_endpoint_urls` item `detectai-dev-cache`, both optional).

## Datastore twins (IaC-owned)

| Verb | Stack | Default port |
|------|-------|--------------|
| `make db-up` / `db-down` | `iac/infra/docker/postgres/compose.yml` (`POSTGRES_PORT`) | 5432 |
| `make cache-up` / `cache-down` | `iac/infra/docker/redis/compose.yml` (`REDIS_PORT`) | 6379 |
| `make mongo-up` (load rig only, internal) | `iac/infra/docker/mongo/compose.yml` | 27017 |

Each twin reads its own `.env` else `.env.example` beside it; a running instance is left untouched. `db-up`/`cache-up` print the host address and the `DATABASE_URL`/`REDIS_ENDPOINT` lines for `infra/environments/.env`. `make clean` downs all three stacks **with volumes — Postgres data goes**.

The image itself (`Dockerfile`): distroless static, nonroot, `EXPOSE 8090`, ships `/app/users`, `/app/healthcheck`, the pinned migrate binary at `/app/migrate`, and migrations at `/migrations` for one-off schema jobs.

## See also

- [Quick Start](../getting-started/quickstart.md) · [Configuration](../getting-started/configuration.md) · [Secrets](secrets.md)
