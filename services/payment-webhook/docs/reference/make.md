# Make Commands

Every verb of this service is a make target run from `services/payment-webhook`; `make help` prints the raw index, and this page is that index plus a purpose for each row. Targets live in five files under `mk/`, and the sections below follow the same order as a working day — set up, run, verify, then the deeper orbits.

## The lifecycle at a glance

```mermaid
graph LR
    START(["start: fresh clone"]) --> ENV["make env<br/>edit the secret in infra/environments/.env"]
    ENV --> QUEUE["make queue-up<br/>the SQS emulator"]
    QUEUE --> RUN["make run<br/>or make build + make up"]
    RUN --> TEST["make test"]
    TEST --> END(["end: verified locally"])
    TEST -.->|"stress a running stack"| LOAD["make load-env<br/>then load-test / load-e2e"] --> END
    TEST -.->|"provision the secrets plane"| AWS["make secrets-check<br/>→ plan → apply"] --> END
```

Details: the [Quick Start](../getting-started/quickstart.md) walks the main line step by step.

## Local — `mk/local.mk`

| Target | What it does | Reach for it when |
|--------|--------------|-------------------|
| `make run` | sources `infra/environments/.env` into the shell, repaints `QUEUE_URL` and `AWS_ENDPOINT_URL_SQS` from `host.docker.internal` to `localhost`, runs the API | everyday development |
| `make env` | copies `infra/environments/.env.example` → `infra/environments/.env` **if missing** | first run; it never overwrites an existing file |
| `make tidy` | resolves and updates `go.mod`/`go.sum` | after pulling dependency changes |
| `make vet` | `go vet ./...` | before pushing anything |

## Docker — `mk/docker.mk`

| Target | What it does | Reach for it when |
|--------|--------------|-------------------|
| `make build` | builds the image (`detectai-payment-webhook`) | before `up`, or to test the Dockerfile |
| `make up` | `queue-up`, then compose up detached, building | same behavior as `make run`, no hot reload |
| `make down` | compose down — the emulator keeps running under its own verbs | when done with the stack |
| `make queue-up` | starts ElasticMQ (SQS on `:9324`, UI on `:3001`); a running emulator is left untouched, never recreated — its in-memory state would drop | before a local run that needs a queue |
| `make queue-down` | the emulator's compose down | cleaning up the emulator |
| `make logs` | compose logs `-f` | a running stack misbehaves |
| `make ps` | compose `ps` | is it even up? |
| `make clean` | down + queue-down + the networks/volumes of both compose projects | odd failures with nothing obviously changed |

## Tests — `mk/tests.mk`

| Target | What it does | Reach for it when |
|--------|--------------|-------------------|
| `make test` | the full suite, module-wide | before pushing anything |
| `make test-unit` | the black-box unit tree (`tests/unit`) | iterating on one validator, the ladder, or the fault mapping |
| `make test-integration` | the prod planes through the seeded floci emulator — skips when it is down | config plane wiring changed |
| `make coverage` | unit + integration coverage of `./internal/...` (needs Docker) | reading the number |
| `make coverage-unit` | unit-only coverage, no Docker required | a quick local check |
| `make coverage-html` | write `coverage.html` from the combined run | browsing uncovered lines |
| `make coverage-check` | fail when combined coverage is below 95% | the local quality gate |

## Load and e2e — `mk/load.mk`

One `infra/environments/.env.load` configures everything, the file's `SCENARIO` line included (`smoke` or `load`) — there are no CLI overrides, so: edit the file, rerun.

| Target | What it does | Reach for it when |
|--------|--------------|-------------------|
| `make load-env` | creates `infra/environments/.env.load` from the template if missing | first run; the file is then the single lever for every knob |
| `make load-test` | container rig: service + k6 on an isolated network (the queue is the running emulator); k6's exit code survives the teardown | throughput, on your own private rig |
| `make load-e2e` | k6 alone, against whatever the file's `API_URL` names | a specific target — `make run`, a docker stack, a Lambda URL, prod |
| `make load-down` | removes the rig and any e2e-run leftovers | cleaning up after either run |

## Targets make calls for you

`load-check` (rejects a missing `infra/environments/.env.load`, a missing `infra/environments/.env`, or an unknown `SCENARIO` before compose runs) fires as an order-only prerequisite of `load-test` and `load-e2e`; `load-down-remote` is the child cleanup verb `load-down` delegates to first. Neither needs to be invoked by hand — they are listed so the index matches `mk/` completely.

## Next Steps

- **[Quick Start](../getting-started/quickstart.md)** — the main line, step by step
- **[Testing](../guides/testing.md)** — what the test targets run and why
- **[Secrets](../guides/secrets.md)** — behind the secrets targets
