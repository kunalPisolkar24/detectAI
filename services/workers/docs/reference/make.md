# Make Commands

Run from `services/workers/`. `make help` prints the raw index; this page annotates it. Targets live in `Makefile` + three files under `mk/` (`local`, `docker`, `tests`). The default goal is `run`.

## Lifecycle at a glance

```mermaid
graph LR
    START(["start: fresh clone"]) --> ENV["make env<br/>edit credentials in infra/environments/.env"]
    ENV --> RUN["make run<br/>or make docker-build + docker-up"]
    RUN --> TEST["make test"]
    TEST --> END(["end: verified locally"])
    TEST -.->|"provision the secrets plane"| AWS["orbit check → plan → apply<br/>workers-secrets (orbit)"] --> END
```

Main line step by step: [Quick Start](../getting-started/quickstart.md). Secrets are **not** make targets — Orbit only ([Secrets](../guides/secrets.md)).

## Local — `mk/local.mk`

| Target | What it does |
|--------|--------------|
| `make run` | sources `infra/environments/.env` if present, repaints `host.docker.internal`→`localhost` for `USERS_BASE_URL`, `PAYMENTS_QUEUE_URL`, `AWS_ENDPOINT_URL_SQS`, then `go run ./cmd/workers` (default goal) |
| `make env` | copies `infra/environments/.env.example` → `infra/environments/.env` **if missing** |
| `make tidy` | `go mod tidy` |
| `make vet` | `go vet ./...` |

## Docker — `mk/docker.mk`

| Target | What it does |
|--------|--------------|
| `make docker-build` | `docker compose -f infra/compose/compose.yml build` (image `detectai-workers:latest`) |
| `make docker-up` | compose `up -d --wait` (waits for the `/app/healthcheck` healthcheck) |
| `make docker-down` | compose `down --remove-orphans` |

ElasticMQ and users are not in this stack — start them separately ([Infrastructure](../guides/infrastructure.md)).

## Tests — `mk/tests.mk`

| Target | What it does |
|--------|--------------|
| `make test` | `go test ./...` (full module; in practice the unit tree) |
| `make test-unit` | `go test ./tests/unit/...` |
| `make test-race` | `go test -race -count=1 ./...` (full suite under the race detector; CI QA step, separate from the coverage run) |
| `make coverage` | unit coverage of `./internal/...` (`-coverpkg`), prints total to `coverage.out` |
| `make coverage-unit` | alias of `coverage` |
| `make coverage-html` | `coverage.html` from the unit run |
| `make coverage-check` | fails when unit coverage is below **95%** (also the CI gate) |

## See also

- [Quick Start](../getting-started/quickstart.md) · [Testing](../guides/testing.md) · [Secrets](../guides/secrets.md)
