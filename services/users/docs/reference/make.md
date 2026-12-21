# Make Commands

Run from `services/users/`. `make help` prints the raw index; this page annotates it. Targets live in `Makefile` + five files under `mk/` (`local`, `docker`, `migrate`, `tests`, `load`). Default goal: `run`.

## Lifecycle at a glance

```mermaid
graph LR
    START(["start: fresh clone"]) --> ENV["make env<br/>check API_KEY in infra/environments/.env"]
    ENV --> DB["make db-up cache-up<br/>Postgres + Redis twins"]
    DB --> MIG["make migrate-install, then migrate-up"]
    MIG --> RUN["make run<br/>or make build + make up"]
    RUN --> TEST["make test"]
    TEST --> END(["end: verified locally"])
    TEST -.->|"stress a running stack"| LOAD["make load-env<br/>then load-test / load-e2e"] --> END
    TEST -.->|"provision the secrets plane"| AWS["orbit check → plan → apply<br/>users-secrets (orbit)"] --> END
```

Main line step by step: [Quick Start](../getting-started/quickstart.md). Secrets are **not** make targets — Orbit only ([Secrets](../guides/secrets.md)).

## Local — `mk/local.mk`

| Target | What it does |
|--------|--------------|
| `make run` | sources `infra/environments/.env` if present, `go run ./cmd/api` (default goal) |
| `make env` | copies `infra/environments/.env.example` → `infra/environments/.env` **if missing** |
| `make tidy` | `go mod tidy` |
| `make vet` | `go vet ./...` |
| `make sqlc-install` | installs the pinned sqlc CLI (v1.31.1) |
| `make sqlc-generate` | generates Go from `database/migrations/` + `database/queries/` |
| `make proto-sync` | re-copies chats/inference protos from sibling services, rewrites `go_package`, `buf generate` |

## Docker — `mk/docker.mk`

| Target | What it does |
|--------|--------------|
| `make build` | builds image `detectai-users` (`PROJECT`) from the service `Dockerfile` |
| `make migrate-up-image` | builds, then applies migrations with the image's `/app/migrate` (sources `.env` unconditionally; local Postgres) |
| `make up` | `db-up` + `cache-up` + `migrate-up`, then compose `up --build -d`; env file is `infra/environments/.env` if present else the `.example` |
| `make down` | compose down; datastores keep running under their own verbs |
| `make logs` | `compose logs -f users` |
| `make ps` | `compose ps` |
| `make db-up` / `db-down` | local Postgres via `iac/infra/docker/postgres/compose.yml` (env file `.env` else `.env.example` there; port `POSTGRES_PORT`); running instance left untouched; down keeps the data volume |
| `make cache-up` / `cache-down` | local Redis via `iac/infra/docker/redis/compose.yml` (same env pattern; `REDIS_PORT`); down discards the ephemeral cache |
| `make clean` | users + Postgres + Redis compose down with volumes — **Postgres data goes** |

`db-up`/`cache-up` print the host address and the `DATABASE_URL`/`REDIS_ENDPOINT` lines to put in `infra/environments/.env`.

## Migrations — `mk/migrate.mk`

| Target | What it does |
|--------|--------------|
| `make migrate-install` | installs the golang-migrate CLI pinned at v4.20.1 |
| `make migrate-check` | verifies the pinned CLI is installed (prerequisite of the targets below) |
| `make migrate-up` | apply all pending migrations against `infra/environments/.env` |
| `make migrate-down` | roll back one migration |
| `make migrate-version` | show the current migration version |
| `make migrate-create name=add_x` | create a paired up/down file (`00000N_add_x`) |

## Tests — `mk/tests.mk`

| Target | What it does |
|--------|--------------|
| `make test` | `go test ./...` (full suite) |
| `make test-unit` | `go test ./tests/unit/...` (no Docker) |
| `make test-integration` | `go test -p 1 ./tests/integration/...` (testcontainers; skips without Docker) |
| `make test-race` | `go test -race -count=1 ./...` (full suite under the race detector; CI QA step, separate from the coverage run) |
| `make coverage` | unit + integration coverage of `./internal/...` (`-coverpkg`), prints total; needs Docker |
| `make coverage-unit` | unit-only coverage → `coverage-unit.out`, no Docker |
| `make coverage-html` | `coverage.html` from the combined run |
| `make coverage-check` | fails when combined coverage < 95% |

## Load — `mk/load.mk`

One file configures everything: `infra/environments/.env.load`, `SCENARIO` line included (`smoke`|`load`). No CLI overrides — edit the file, rerun.

| Target | What it does |
|--------|--------------|
| `make load-env` | creates `infra/environments/.env.load` from `.env.load.example` if missing |
| `make load-test` | container rig (users + k6, isolated network; Postgres/Redis are the running local stacks, Mongo joins when `DOWNSTREAM_SERVICES=true`); k6 exit code survives teardown |
| `make load-e2e` | k6 alone against the file's `API_URL` |
| `make load-down` | removes rig + e2e leftovers (delegates to `load-down-remote` first) |

Internal: `load-check` (called by both load runs) rejects missing `.env.load`, missing `infra/environments/.env`, unknown `SCENARIO`, or a `DOWNSTREAM_SERVICES` value other than `true|false`. `mongo-up` starts the local Mongo stack when downstream is on. `db-up`/`cache-up`/`migrate-up` are order-only prerequisites of `load-test`.

## See also

- [Quick Start](../getting-started/quickstart.md) · [Testing](../guides/testing.md) · [Secrets](../guides/secrets.md)
