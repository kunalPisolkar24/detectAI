# Running: service loop, Lambda mode, Docker, probes, and refused boots

Use this file to run the service and diagnose a refused boot. Run every command from `services/scheduler/`. Restart after every env edit. Config resolves once per boot.

## Service mode: local loop

- `make env` creates `infra/environments/.env` from `infra/environments/.env.example` only when the file is missing. It never overwrites an existing file.
- Set a real `USERS_API_KEY` of at least 16 characters in `infra/environments/.env` after `make env`. It must equal the users service `API_KEY` locally. Set `USERS_BASE_URL` to a reachable users service. The example file ships commented-out specs and a dummy license key; a blank OTel endpoint is the safe explicit off switch.
- `make run` sources `infra/environments/.env` into the shell when present, repaints `host.docker.internal` to `localhost` in `USERS_BASE_URL` only, and runs `go run ./cmd/scheduler`. The repaint lets one env file serve host runs and containers.
- A direct `go run ./cmd/scheduler` from the service root reads `infra/environments/.env` when present. See [config](config.md) for the default path rule.
- Leave every `*_SPEC` unset to boot with cron registering nothing. The process then serves probes only, and jobs fire only when an operator sets a spec and restarts.

## First checks

- `GET /api/v1/health` returns `{"status":"ok"}` with no credential.
- `GET /api/v1/ready` returns `{"status":"ready"}` with no credential. Neither probe checks the users service, the config plane, or telemetry.
- A firing job is the first users-reachability evidence: watch the runner `job completed` / `job failed` slog lines and the job histograms. See [observability](observability.md).

## Cron specs

- Specs are `robfig/cron` strings read from `SESSION_CLEANUP_SPEC`, `PAYMENT_SWEEP_SPEC`, `PAYMENT_EVENTS_CLEANUP_SPEC`, and `PAYMENT_BATCH_SPEC`. The template comments one example per job; choose schedules deliberately before enabling any job.
- A set spec that fails `AddFunc` refuses the boot naming the job. An unset spec refuses nothing.
- A firing whose job fails does not stop cron and does not exit the process. The runner logs and records it; the next tick proceeds.

## Docker

- `make docker-build` builds image `detectai-scheduler:latest` from the service `Dockerfile` via `infra/compose/compose.yml`. The image is distroless, nonroot, amd64, with `PORT=8095` and entrypoint `/app/scheduler`.
- `make docker-up` runs compose up detached and waits. `make docker-down` removes the stack with orphans.
- Compose reads `infra/environments/.env` as the service `env_file`. It maps `${PORT:-8095}` on the host to the same container port and adds `host.docker.internal:host-gateway`, so the example `USERS_BASE_URL=http://host.docker.internal:8090` reaches a host-side users service.
- Changing env `PORT` moves the host mapping and the listen port together, because both sides read the same variable in the same file.

## Probes at runtime

- The compose healthcheck runs `/app/healthcheck`: an HTTP `GET` to `127.0.0.1:<PORT>/api/v1/ready` with a 3-second client timeout, exit 1 on error or non-200. It sends a real probe request, unlike a TCP dial. A passing healthcheck proves the router serves ready with a 200.
- Treat the healthcheck as a liveness signal for the probe surface only. It proves nothing about users reachability, cron registration, or telemetry export.

## Lambda mode

- Select Lambda mode by letting the runtime inject `AWS_LAMBDA_RUNTIME_API`. Setting it non-empty locally starts `lambda.Start`, which blocks on the Runtime API; there is no local Lambda emulator target in the `Makefile`. Exercise the handler through unit tests instead. See [testing](testing.md).
- Invoke with constant EventBridge JSON naming one job, one rule per job: `{"job":"payment-events-process"}`. A blank or unknown job returns an error to EventBridge; retries and dead-letter handling stay with EventBridge.
- Telemetry flushes after every invocation because the container stays warm. The function execution role needs Secrets Manager and SSM read access, CloudWatch Logs writes, and network reachability to the users service.
- Provision the function, its role, and its schedules outside this service, per the `iac` skill. This tree asserts no memory, timeout, or schedule numbers for that target.

## Refused boots

| Refusal | Cause | Fix |
|---|---|---|
| Flick error naming `ENV_TYPE` | Value is neither unset, `dev`, nor `prod` | Set `ENV_TYPE=dev` or `ENV_TYPE=prod`; restart |
| `PORT` error | Present `PORT` blank, non-numeric, or outside 1–65535 | Set a valid port or remove the key; restart |
| Duration error naming a timeout/lease/retention key | Present value blank, unparsable, or not positive | Set a positive Go duration such as `30s`; restart |
| Batch lease error | `PAYMENT_BATCH_TIMEOUT` at or over `PAYMENT_BATCH_LEASE` | Shorten the timeout or lengthen the lease; restart |
| `USERS_BASE_URL` error | Missing, or not an `http`/`https` URL with a host | Seed a full users base URL; restart |
| `USERS_API_KEY` error | Missing, blank, or under 16 characters after trim | Seed the users `API_KEY` value; restart |
| `PADDLE_ENVIRONMENT` error | Present and neither `sandbox` nor `production` | Set the deployment environment; restart |
| Endpoint gate error | OTel endpoint set, license key missing or under 16 characters | Seed `NEW_RELIC_LICENSE_KEY`, or blank the endpoint; restart |
| Sample ratio error | Ratio outside `(0, 1]`, including `NaN` | Set a ratio in the interval; restart |
| Region error on prod | No region resolves through the SDK default chain | Set `AWS_REGION` in the environment; restart |
| Dotenv malformed error | A line without `=` in `infra/environments/.env` | Fix the named line; restart |
| Overlap error on prod | One key seeded in both prod planes | Remove the duplicate seed, re-apply through Orbit, restart |
| Secrets or SSM fetch error on prod | Plane read failed at construction | Fix the plane or the runtime role through Orbit, restart |
| Cron spec error naming a job | Non-empty `*_SPEC` fails cron parsing | Fix or blank the spec; restart |
| Telemetry exporter error | Endpoint set but malformed for exporter construction | Fix `OTEL_EXPORTER_OTLP_ENDPOINT`, or blank it for the null boot; restart |

## Configuration locations

| Target | File |
|---|---|
| Local app shell | `infra/environments/.env`, from `.env.example`, via `make run` |
| Direct `go run` dotenv plane | `infra/environments/.env` in the working directory, when present |
| Docker app | `infra/environments/.env` through compose `env_file` |
| Docker Compose definition | `infra/compose/compose.yml` |
| AWS secrets stack | `infra/environments/.env`, consumed by Orbit per the `iac` skill |

[Back to the briefing](../SKILL.md)
