# Make Commands

Run from `services/payment-webhook/`. `make help` prints the index; targets live in `Makefile` + `mk/local.mk`, `mk/docker.mk`, `mk/tests.mk`, `mk/load.mk`. There are no secrets make targets — seeding is Orbit (see [Secrets](../guides/secrets.md)).

## Lifecycle

```mermaid
graph LR
    START(["start: fresh clone"]) --> ENV["make env<br/>edit the secret in infra/environments/.env"]
    ENV --> QUEUE["make queue-up<br/>the SQS emulator"]
    QUEUE --> RUN["make run<br/>or make build + make up"]
    RUN --> TEST["make test"]
    TEST --> END(["end: verified locally"])
    TEST -.->|"stress a running stack"| LOAD["make load-env<br/>then load-test / load-e2e"] --> END
    TEST -.->|"provision the secrets plane"| AWS["Orbit: check → plan → apply<br/>payment-webhook-secrets"] --> END
```

Main line step by step: [Quick Start](../getting-started/quickstart.md).

## Local — `mk/local.mk`

| Target | What it does |
|--------|--------------|
| `make run` | sources `infra/environments/.env`, repaints `QUEUE_URL` + `AWS_ENDPOINT_URL_SQS` `host.docker.internal`→`localhost`, `go run ./cmd/api` |
| `make env` | copies `infra/environments/.env.example` → `infra/environments/.env` if missing (never overwrites) |
| `make tidy` | `go mod tidy` |
| `make vet` | `go vet ./...` |

## Docker — `mk/docker.mk`

| Target | What it does |
|--------|--------------|
| `make build` | builds image `detectai-payment-webhook` |
| `make up` | `queue-up`, then compose up detached (`--build`); `env_file` is `infra/environments/.env` (make passes `--env-file`, falling back to the example if `.env` is missing, but compose.yml's own `env_file` still names `.env` — run `make env` first) |
| `make down` | compose down; emulator keeps running |
| `make queue-up` | starts ElasticMQ (SQS :9324, UI :3001); a running emulator is left untouched — recreate would drop its in-memory queues |
| `make queue-down` | emulator compose down |
| `make logs` | compose logs `-f` (payment-webhook) |
| `make ps` | compose ps |
| `make clean` | down + queue-down + volumes for both compose projects |

## Tests — `mk/tests.mk`

| Target | What it does |
|--------|--------------|
| `make test` | full suite, module-wide (`go test ./...`) |
| `make test-unit` | `tests/unit/...` (no Docker) |
| `make test-integration` | `tests/integration/...` — floci config + testcontainers queue; skips when emulator/Docker down |
| `make test-race` | `go test -race -count=1 ./...` (full suite under the race detector; CI QA step, separate from the coverage run) |
| `make coverage` | unit + integration coverage of `./internal/...`, prints total (needs Docker) |
| `make coverage-unit` | unit-only coverage |
| `make coverage-html` | `coverage.html` from the combined run |
| `make coverage-check` | fail when combined coverage < 95% |

## Load — `mk/load.mk`

One lever: `infra/environments/.env.load` (`SCENARIO` included, no CLI overrides).

| Target | What it does |
|--------|--------------|
| `make load-env` | create `.env.load` from template if missing |
| `make load-test` | container rig (service + k6, isolated network; queue = running emulator); k6 exit code survives teardown |
| `make load-e2e` | k6 alone against `API_URL` in `.env.load` |
| `make load-down` | removes rig + e2e leftovers |

Internal helpers (prerequisites, not hand-run): `load-check` (rejects missing `.env.load`/`.env` or unknown `SCENARIO` before compose; order-only prereq of `load-test`/`load-e2e`), `load-down-remote` (child cleanup `load-down` delegates to).

## Next

- **[Quick Start](../getting-started/quickstart.md)** — main line
- **[Testing](../guides/testing.md)** — what the suites run
- **[Secrets](../guides/secrets.md)** — Orbit provisioning (no make targets)
