# Make Commands

Run from `services/scheduler/`. `make help` prints the raw index; this page annotates it. Targets live in `Makefile` + three files under `mk/` (`local`, `docker`, `tests`). The default goal is `run` — bare `make` starts the dev service.

## Lifecycle at a glance

```mermaid
graph LR
    START(["start: fresh clone"]) --> ENV["make env<br/>edit USERS_API_KEY in infra/environments/.env"]
    ENV --> RUN["make run<br/>service on :8095"]
    RUN --> TEST["make test / make coverage-check"]
    TEST --> DOCKER["make docker-build + docker-up"]
    DOCKER --> END(["end"])
    TEST -.->|"provision the prod planes"| AWS["orbit check → plan → apply<br/>scheduler-secrets (orbit)"] --> END
```

Secrets are **not** make targets — Orbit only ([Secrets](../guides/secrets.md)).

## Local — `mk/local.mk`

| Target | What it does |
|--------|--------------|
| `make` / `make run` | sources `infra/environments/.env` if present, repaints `host.docker.internal`→`localhost` in `USERS_BASE_URL`, `go run ./cmd/scheduler` (default goal) |
| `make env` | copies `infra/environments/.env.example` → `infra/environments/.env` **if missing** |
| `make tidy` | `go mod tidy` |
| `make vet` | `go vet ./...` |

## Docker — `mk/docker.mk`

| Target | What it does |
|--------|--------------|
| `make docker-build` | `docker compose -f infra/compose/compose.yml build` (image `detectai-scheduler:latest`) |
| `make docker-up` | compose `up -d --wait` — waits for the `/app/healthcheck` → `/api/v1/ready` healthcheck |
| `make docker-down` | compose `down --remove-orphans` |

Compose reads `infra/environments/.env` via `env_file: ../environments/.env`, maps `${PORT:-8095}`, grants `host.docker.internal:host-gateway`, and limits the container to 0.5 CPU / 256 MiB.

## Tests — `mk/tests.mk`

| Target | What it does |
|--------|--------------|
| `make test` | `go test ./...` (the whole module; unit tree only — no integration/load suites exist) |
| `make test-unit` | `go test ./tests/unit/...` |
| `make test-race` | `go test -race -count=1 ./...` (full suite under the race detector; CI QA step, separate from the coverage run) |
| `make coverage` | unit coverage of `./internal/...` (`-coverpkg`), prints total |
| `make coverage-unit` | alias of `coverage` |
| `make coverage-html` | `coverage.html` from the unit run |
| `make coverage-check` | fails when unit coverage is below **95%** (also the CI gate) |

## See also

- [Quick Start](../getting-started/quickstart.md) · [Testing](../guides/testing.md) · [Secrets](../guides/secrets.md)
