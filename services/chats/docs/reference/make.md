# Make Commands

Run from `services/chats/`. `make help` prints the raw index; this page annotates it. Targets live in `Makefile` + four files under `mk/` (`local`, `docker`, `tests`, `load`).

## Lifecycle at a glance

```mermaid
graph LR
    START(["start: fresh clone"]) --> ENV["make env<br/>edit the key in infra/environments/.env"]
    ENV --> DB["make db-up cache-up<br/>Mongo + Redis"]
    DB --> RUN["make run<br/>or make build + make up"]
    RUN --> TEST["make test"]
    TEST --> END(["end: verified locally"])
    TEST -.->|"stress a running stack"| LOAD["make load-env<br/>then load-test / load-e2e"] --> END
    TEST -.->|"provision the secrets plane"| AWS["orbit check → plan → apply<br/>chats-secrets (orbit)"] --> END
```

Main line step by step: [Quick Start](../getting-started/quickstart.md). Secrets are **not** make targets — Orbit only ([Secrets](../guides/secrets.md)).

## Local — `mk/local.mk`

| Target | What it does |
|--------|--------------|
| `make run` | sources `infra/environments/.env`, repaints `host.docker.internal`→`localhost` for Mongo/Redis/AWS endpoints, `go run ./cmd/api` (default goal) |
| `make env` | copies `infra/environments/.env.example` → `infra/environments/.env` **if missing** |
| `make tidy` | `go mod tidy` |
| `make vet` | `go vet ./...` |

## Docker — `mk/docker.mk`

| Target | What it does |
|--------|--------------|
| `make build` | builds image `detectai-chats` (`PROJECT`) from the service `Dockerfile` |
| `make up` | `db-up` + `cache-up`, then compose `up --build -d`; env file is `infra/environments/.env` if present else the `.example` |
| `make down` | compose down; datastores keep running under their own verbs |
| `make stop-all` | `down` + `cache-down` + `db-down`; volumes stay, Mongo data kept |
| `make logs` | `compose logs -f chats` |
| `make ps` | `compose ps` |
| `make db-up` / `db-down` | local Mongo via `iac/infra/docker/mongo/compose.yml` (env file `.env` else `.env.example` there; port `MONGO_PORT`); running instance left untouched; down keeps the data volume |
| `make cache-up` / `cache-down` | local Redis via `iac/infra/docker/redis/compose.yml` (same env pattern; `REDIS_PORT`); down discards the ephemeral cache |
| `make clean` | chats + mongo + redis compose down, dropping their volumes — **Mongo data goes** |

`db-up`/`cache-up` print the host `uri`/`addr` and the `host.docker.internal` values to put in `infra/environments/.env` for container runs.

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
| `make load-test` | container rig (chats + k6, isolated network; Mongo/Redis are the running local stacks); k6 exit code survives teardown |
| `make load-e2e` | k6 alone against the file's `API_URL` |
| `make load-down` | removes rig + e2e leftovers (delegates to `load-down-remote` first) |

Internal: `load-check` (called by both load runs) rejects missing `.env.load`, missing `infra/environments/.env`, or unknown `SCENARIO`. `db-up`/`cache-up` are order-only prerequisites of `load-test`.

## See also

- [Quick Start](../getting-started/quickstart.md) · [Testing](../guides/testing.md) · [Secrets](../guides/secrets.md)
