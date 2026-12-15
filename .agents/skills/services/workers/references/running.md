# Running: service mode, Lambda mode, Docker, probes, and refused boots

Use this file to run the service and diagnose a refused boot. Run every command from `services/workers/`. Restart after every env edit. Config resolves once per boot.

## Local loop

- `make env` creates `infra/environments/.env` from `infra/environments/.env.example` only when the file is missing. It never overwrites an existing file.
- Set a real `USERS_API_KEY` of at least 16 characters in `infra/environments/.env` after `make env`, equal to the users service `API_KEY`. The example placeholder passes the floor and authenticates nowhere.
- Start the external twins yourself. No make target in this tree starts ElasticMQ or the users service. The shared ElasticMQ compose lives at `iac/infra/docker/elasticmq/compose.yml` and listens on 9324; the example env points SQS there and the Secrets Manager and SSM endpoints at a local AWS emulator on 4566.
- `make run` sources `infra/environments/.env` into the shell, repaints `USERS_BASE_URL`, `PAYMENTS_QUEUE_URL`, and `AWS_ENDPOINT_URL_SQS` from `host.docker.internal` to `localhost`, and runs `go run ./cmd/workers`. The repaint covers those three keys only, so one env file serves host runs and containers.
- Read no dotenv file on a direct `go run ./cmd/workers` unless `infra/environments/.env` exists in the working directory. See [config](config.md) for the default path rule.

## Service mode versus Lambda mode

- Unset `AWS_LAMBDA_RUNTIME_API` for a local run: the binary boots the probe server and the long-poll goroutine. This is the only mode `make run` and compose exercise.
- Set `AWS_LAMBDA_RUNTIME_API` and the same binary enters `lambda.Start`. It then expects a real Lambda Runtime API endpoint, serves no HTTP, and polls no queue. No local Lambda emulator target exists in `mk/`; do not fake one by setting the variable on a host run.
- In Lambda, one SQS event source mapping per queue invokes the handler, and the mapping deletes successes and redelivers returned failures. Provision the queues through IaC (`iac-infra` skill); provision the function, its role, the mappings, and the alarms outside this tree. This tree provisions nothing.

## First checks

- `GET /api/v1/health` returns `{"status":"ok"}` with no credential.
- `GET /api/v1/ready` returns `{"status":"ready"}` with no credential. Neither probe checks a queue, the users service, the config plane, or telemetry.
- Queue consumption has no HTTP surface. Confirm it by the `batch completed` log lines and by messages leaving the ElasticMQ queue, not by a probe.

## Docker

- `make docker-build` builds image `detectai-workers:latest` from the service `Dockerfile` through `infra/compose/compose.yml`.
- `make docker-up` runs compose up detached and waits. `make docker-down` stops the stack and removes orphans.
- Compose reads `infra/environments/.env` as the service `env_file`, pins the container port mapping to `${PORT:-8096}` on both sides, sets a 15-second stop grace, and limits the container to 0.50 CPU and 256M.
- Compose starts only this service. It declares no dependency on ElasticMQ or users; both must already be reachable at the addresses in the env file, or batches fail and redeliver while the probes stay green.
- The image is one amd64 binary pair on a distroless nonroot runtime: `/app/workers` as entrypoint, `/app/healthcheck` beside it, `PORT=8096` preset. The same entrypoint serves compose and Lambda; the runtime-API check inside the binary picks the mode.

## Probes at runtime

- Compose healthcheck runs `/app/healthcheck` every 30 seconds with a 3-second timeout and 3 retries. The binary sends an HTTP `GET` to `http://127.0.0.1:$PORT/api/v1/ready` (`8096` when `PORT` is unset) under a 3-second client timeout and exits 1 on any error or non-200.
- Treat a passing compose healthcheck as proof that the ready handler serves only. It proves nothing about SQS reachability, users reachability, or a seeded config plane.

## Refused boots

| Refusal | Cause | Fix |
|---|---|---|
| Flick error naming `ENV_TYPE` | Value is neither unset, `dev`, nor `prod` | Set `ENV_TYPE=dev` or `ENV_TYPE=prod`; restart |
| `PORT` error | Present `PORT` blank, non-numeric, or outside 1–65535 | Set a valid port or remove the key; restart |
| Duration error | `DRAIN_TIMEOUT`, `POLL_WAIT`, or `INGEST_TIMEOUT` unparsable or not positive, or `POLL_WAIT` above 20s | Set a positive Go duration, `POLL_WAIT` at most 20s; restart |
| `USERS_BASE_URL` error | Missing or not an `http(s)` URL with a host | Seed a full users base URL; restart |
| `USERS_API_KEY` error | Missing, blank, or under 16 characters after trim | Seed a value of 16 or more characters, equal to users `API_KEY`; restart |
| `PADDLE_ENVIRONMENT` error | Non-blank value other than `sandbox` or `production` | Set the environment users runs; restart |
| `PAYMENTS_QUEUE_URL` error | Missing or not an `http(s)` URL with a host | Seed a full SQS queue URL; restart |
| `AWS_ENDPOINT_URL_SQS` error | Present, non-blank, and malformed | Seed a valid endpoint URL or remove the key; restart |
| Endpoint gate error | OTel endpoint set, license key missing or under 16 characters | Seed `NEW_RELIC_LICENSE_KEY`, or blank the endpoint; restart |
| Sample ratio error | Present value outside `(0, 1]`, including `NaN` | Set a ratio in the interval; restart |
| Region error on prod | No region resolves through the SDK default chain | Set `AWS_REGION` in the environment; restart |
| Dotenv malformed error | A line without `=` in `infra/environments/.env` | Fix the named line; restart |
| Overlap error on prod | One key seeded in both prod planes | Remove the duplicate seed, re-apply through Orbit, restart |
| Secrets or SSM fetch error on prod | Plane read failed at construction | Fix the plane or the runtime role through Orbit, restart |

- In Lambda mode the same refusals never exit the process. `LambdaHandler` converts a boot failure into a `failedHandler` that returns the error on every invocation, so every record redelivers until the cold-start fault is fixed and a new environment is live.

## Configuration locations

| Target | File |
|---|---|
| Local app shell | `infra/environments/.env`, from `.env.example`, via `make run` |
| Direct `go run` dotenv plane | `infra/environments/.env` in the working directory, when present |
| Docker app | `infra/environments/.env` through compose `env_file` |
| AWS secrets stack | `infra/environments/.env`, consumed by Orbit per the `iac-config` skill |

[Back to the briefing](../SKILL.md)
