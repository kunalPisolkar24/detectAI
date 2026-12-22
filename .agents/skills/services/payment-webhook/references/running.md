# Running: local loop, Docker, probes, and refused boots

Use this file to run the service and diagnose a refused boot. Run every command from `services/payment-webhook/`. Restart after every env edit. Config resolves once per boot.

## Local loop

- `make env` creates `infra/environments/.env` from `infra/environments/.env.example` only when the file is missing. It never overwrites an existing file.
- Set a real `PADDLE_WEBHOOK_SECRET` of at least 16 characters in `infra/environments/.env` after `make env`. The example placeholder passes the floor and signs nothing real.
- `make queue-up` starts the shared ElasticMQ emulator from `iac/infra/docker/elasticmq/compose.yml`. A running emulator stays untouched; recreating it drops its in-memory queue state.
- `make run` sources `infra/environments/.env` into the shell, repaints `QUEUE_URL` and `AWS_ENDPOINT_URL_SQS` from `host.docker.internal` to `localhost`, and runs `go run ./cmd/api`. The repaint lets one env file serve host runs and containers.
- A direct `go run ./cmd/api` from the service root reads `infra/environments/.env` when present. See [config](config.md) for the default path rule.

## First checks

- `GET /api/v1/health` returns `{"status":"ok"}` with no signature.
- `GET /api/v1/ready` returns `{"status":"ready"}` with no signature. Neither probe checks the queue, the config plane, or telemetry.
- `POST /api/v1/webhook/paddle` requires a valid `Paddle-Signature` header over the raw body. A valid signed delivery returns `{"status":"queued"}` only after the SQS send succeeds.

## Docker

- `make build` builds image `detectai-payment-webhook` from the service `Dockerfile`.
- `make up` runs `queue-up` first, then compose up detached, then prints `ps`.
- Compose reads `infra/environments/.env` as the service env file when present and the example file otherwise. The same file seeds local runs, containers, and Orbit seeding.
- Compose pins the in-container `PORT` to 8080 and maps `${PORT:-8080}` on the host to container port 8080. Changing env `PORT` moves the host port only.
- `make logs` follows the `payment-webhook` service. `make down` stops the service stack and leaves the emulator running. `make clean` removes both stacks with their volumes.

## Probes at runtime

- Compose healthcheck runs `/app/healthcheck`: a TCP dial to `127.0.0.1` on `AWS_LWA_PORT` (default 8080) with a 2-second timeout, exit 1 on failure. The binary sends no HTTP request. A passing compose healthcheck proves a listening socket only.
- The image sets `AWS_LWA_PORT=8080` and `AWS_LWA_READINESS_CHECK_PATH=/api/v1/ready` for the Lambda Web Adapter. The adapter binary stays inert outside Lambda; the same image runs the app directly under compose.
- Treat the HTTP probes and the TCP healthcheck as different signals. The HTTP ready probe proves the router serves. The TCP dial proves the socket accepts.

## Deployment front door

- Deploy the same image behind the Lambda Web Adapter when the target is Lambda. Boot, config planes, and routes stay identical across runtimes.
- Read `docs/concepts/architecture.md` for the deployment front-door discussion. This skill asserts no memory, function-timeout, or gateway-timeout numbers for that target.

## Refused boots

| Refusal | Cause | Fix |
|---|---|---|
| Flick error naming `ENV_TYPE` | Value is neither unset, `dev`, nor `prod` | Set `ENV_TYPE=dev` or `ENV_TYPE=prod`; restart |
| `PORT` error | Present `PORT` blank, non-numeric, or outside 1–65535 | Set a valid port or remove the key; restart |
| Secret error naming `PADDLE_WEBHOOK_SECRET` | Missing, blank, or under 16 characters after trim | Seed a value of 16 or more characters; restart |
| `QUEUE_URL` error | Missing, wrong scheme, no host, or fewer than two path segments | Seed a full SQS queue URL; restart |
| Endpoint gate error | OTel endpoint set, license key missing or under 16 characters | Seed `NEW_RELIC_LICENSE_KEY`, or blank the endpoint; restart |
| Sample ratio error | Ratio outside `(0, 1]`, including `NaN` | Set a ratio in the interval; restart |
| Region error on prod | No region resolves through the SDK default chain | Set `AWS_REGION` in the environment; restart |
| Dotenv malformed error | A line without `=` in `infra/environments/.env` | Fix the named line; restart |
| Overlap error on prod | One key seeded in both prod planes | Remove the duplicate seed, re-apply through Orbit, restart |
| Secrets or SSM fetch error on prod | Plane read failed at construction | Fix the plane or the runtime role through Orbit, restart |

## Configuration locations

| Target | File |
|---|---|
| Local app shell | `infra/environments/.env`, from `.env.example`, via `make run` |
| Direct `go run` dotenv plane | `infra/environments/.env` in the working directory, when present |
| Docker app | `infra/environments/.env` through compose `env_file` |
| Load rig and e2e rig | `infra/environments/.env.load`, from `.env.load.example` |
| AWS secrets stack | `infra/environments/.env`, consumed by Orbit per the `iac-config` skill |

[Back to the briefing](../SKILL.md)
