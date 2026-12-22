# Quick Start

Local loop: `make env` → edit `.env` → `make run` → probes → one cron-fired job. All commands run from `services/scheduler/`. The users service must be reachable at `USERS_BASE_URL` for a job to do real work.

## Steps

1. **Create the env file** (copies the template only if missing):

   ```sh
   make env
   ```

2. **Set the users credential** in `infra/environments/.env` — boot requires ≥ 16 characters, and the value must equal the users service `API_KEY` (see [Secrets](../guides/secrets.md)). The template placeholder passes the length check; replace it for anything real.

   ```ini
   USERS_API_KEY=local-dev-api-key-16-chars
   ```

3. **Run** — sources `.env` into the shell, repaints `host.docker.internal` → `localhost` in `USERS_BASE_URL`, then `go run ./cmd/scheduler` (service mode, port `PORT`, default 8095):

   ```sh
   make run
   ```

   A direct `go run ./cmd/scheduler` reads `infra/environments/.env` itself (path relative to the working directory; missing file = empty plane, values from the process environment). The template's `USERS_BASE_URL=http://host.docker.internal:8090` is container-shaped — on a host where that name does not resolve, use `make run` or export a localhost URL yourself.

4. **Probes** (no credential needed; both are static 200s that check nothing downstream):

   ```sh
   curl http://localhost:8095/api/v1/health
   # {"status":"ok"}
   curl http://localhost:8095/api/v1/ready
   # {"status":"ready"}
   ```

5. **Fire a job** — there is no HTTP trigger endpoint and no CLI verb. Set the job's cron spec in `.env`, restart (config is boot-frozen), and watch the JSON logs:

   ```ini
   PAYMENT_BATCH_SPEC=@every 10s
   SESSION_CLEANUP_SPEC=0 * * * *
   ```

   ```sh
   make run
   # {"time":"...","level":"INFO","msg":"job completed","job":"payment-events-process","status":"success","duration_ms":42,"deleted":0,"canceled":0,"applied":3,"stale":0,"ignored":0,"retried":0,"orphaned":0}
   ```

   Specs are empty in the template, so a fresh `make run` fires nothing until you set one. Accepted forms are robfig/cron's: standard 5-field cron or descriptors such as `@every 1m`. An invalid set spec fails the boot.

## First-run path

```mermaid
graph LR
    START(["start"]) --> ENV["make env<br/>creates infra/environments/.env"]
    ENV --> KEY["edit USERS_API_KEY<br/>(= users API_KEY, ≥ 16 chars)"]
    KEY --> RUN["make run<br/>service on :8095"]
    RUN --> PROBE["curl /api/v1/health + /api/v1/ready"]
    PROBE --> SPEC{"a *_SPEC set?"}
    SPEC -->|"no"| IDLE["probes serve,<br/>no job fires"]
    SPEC -->|"yes"| FIRE["cron tick → runner →<br/>one users call → job completed log"]
    IDLE --> END(["end"])
    FIRE --> END
```

## Docker instead

```sh
make docker-build
make docker-up        # detached, --wait; healthcheck = /app/healthcheck → /api/v1/ready
curl http://localhost:8095/api/v1/health
make docker-down
```

Compose reads `infra/environments/.env` via `env_file` (no repaint inside the container; `host.docker.internal` reaches the host users service). Full index: [Make Commands](../reference/make.md).

## Lambda mode

Selected when `AWS_LAMBDA_RUNTIME_API` is non-empty — there is no local flag for it. The same binary runs under the Lambda runtime; EventBridge Scheduler sends constant JSON such as `{"job":"payment-events-process"}`. Probes and cron do not run in this mode. See [Architecture](../concepts/architecture.md).

## Next

- **[Configuration](configuration.md)** — every key, default, and fail-fast rule
- **[Jobs and Scheduling](../concepts/jobs-and-scheduling.md)** — triggers, timeouts, failure rules
- **[Make Commands](../reference/make.md)** — every target
