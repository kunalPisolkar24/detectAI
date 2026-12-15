# Running: local loop, Docker, migrations, probes, and refused boots

Use this file to run the service and diagnose a refused boot. Run every command from `services/users/`. Restart after every env edit. Config resolves once per boot.

## Local loop

- `make env` creates `infra/environments/.env` from `infra/environments/.env.example` only when the file is missing. It never overwrites an existing file.
- Set a real `API_KEY` (16+ characters) in `infra/environments/.env` after `make env`. `DATABASE_URL` and `REDIS_ENDPOINT` in the template are `localhost`-shaped for host runs. Lower the template's `OTEL_EXPORTER_OTLP_ENDPOINT` away, or seed a real `NEW_RELIC_LICENSE_KEY`, before booting.
- `make db-up` starts the shared local Postgres stack from `iac/infra/docker/postgres/` and `make cache-up` starts the shared local Redis stack from `iac/infra/docker/redis/`. A running instance stays untouched; `db-down` keeps the Postgres volume and `cache-down` drops the ephemeral cache. Ports and credentials live in those stacks' env files (defaults 5432/`users`/`users_db`, 6379).
- Apply schema before serving: `make migrate-install` once if the pinned CLI is missing, then `make migrate-up`. `make migrate-up-image` is the same result through the built image's `/app/migrate` (host network, `DATABASE_URL` from the env file). `make migrate-down` rolls back one migration; `make migrate-version` prints the current version; `make migrate-create name=<name>` creates the next paired files.
- `make run` sources `infra/environments/.env` into the shell when present and runs `go run ./cmd/api`. There is no host repaint: the template already names `localhost` for host runs, and compose overrides the two endpoints for containers.
- A direct `go run ./cmd/api` from the service root reads `infra/environments/.env` when present. See [config](config.md) for the default path rule.

## First checks

- `GET /api/v1/health` returns `{"status":"ok"}` with no identity header.
- `GET /api/v1/ready` returns `{"status":"ready"}` when Postgres answers a ping within 2s, and 503 `{"status":"database unreachable"}` when it does not. Neither probe checks Redis, downstream clients, or telemetry.
- An RPC needs `x-api-key` on every call, plus `X-Session-Id` on the twenty-seven session procedures — never `x-user-id`; the server derives the user from the session. There is no reflection surface to list the schema with. See [api](api.md).
- A migrated-but-empty Postgres boots fine and serves refusals; schema presence is a migration concern, not a boot check.

## Docker

- `make build` builds image `detectai-users` from the service `Dockerfile`: static `users` and `healthcheck` binaries plus the pinned `/app/migrate` binary and `/migrations` on a distroless nonroot base, serving on 8090.
- `make up` runs `db-up` and `cache-up`, applies migrations, then compose up detached and prints `ps`.
- Compose reads `infra/environments/.env` as the service `env_file` — run `make env` first; there is no example-file fallback in `compose.yml`. The same file seeds local runs, containers, and Orbit seeding.
- Compose pins the in-container `PORT` to 8090 and maps `${PORT:-8090}` on the host to container port 8090. Changing env `PORT` moves the host port only. `DATABASE_URL` and `REDIS_ENDPOINT` are overridden in compose to `host.docker.internal` forms regardless of the env file.
- `make logs` follows the `users` service. `make down` stops the service stack and leaves the datastores running. `make clean` removes the service stack and both datastore stacks with the Postgres volume.

## Probes at runtime

- The compose healthcheck runs `/app/healthcheck`: an HTTP GET to `127.0.0.1:$PORT/api/v1/ready` (`PORT` from the environment, default 8090) with a 3-second timeout, exit 1 on any non-200 or dial failure. The binary sends a real HTTP request; it is not a TCP dial.
- Treat the HTTP probes and the healthcheck binary as one signal chain: the binary proves the ready handler answers, which proves the router serves and Postgres answered. It proves nothing about Redis, downstream clients, or the config plane.
- The image carries no Lambda web-adapter front door and no second runtime mode. The same binary runs under compose and as the deployed container.

## Refused boots

| Refusal | Cause | Fix |
|---|---|---|
| Flick error naming `ENV_TYPE` | Value is neither unset, `dev`, nor `prod` | Set `ENV_TYPE=dev` or `ENV_TYPE=prod`; restart |
| `PORT` error | Present `PORT` blank, non-numeric, or outside 1–65535 | Set a valid port or remove the key; restart |
| `DATABASE_URL` error | Missing, or not `postgres://` / `postgresql://` shaped | Seed a Postgres DSN; restart |
| `REDIS_ENDPOINT` error | Missing, or not `redis://` / `rediss://` shaped | Seed a Redis endpoint; restart |
| Cache setup error | Endpoint shaped correctly but unparsable by the Redis client | Fix the endpoint URL; restart |
| `API_KEY` error | Missing, or under 16 characters after trim | Seed a value of 16 or more characters; restart |
| `GOOGLE_CLIENT_ID` error | Missing or blank | Seed the OAuth client id; restart |
| Duration error naming a timeout/TTL key | Present value unparsable, blank, or non-positive | Set a positive Go duration such as `3s`; restart |
| Session/lock cross-check error | `SESSION_MAX_LIFETIME` below `SESSION_TTL`, or `LOCK_TTL` not above `QUERY_TIMEOUT` + 1s | Lengthen the larger bound; restart |
| Rate-limit error | A max present, non-blank, non-integer, or non-positive | Set a positive integer or blank the key; restart |
| Geo error | `GEO_TRACKING_ENABLED` non-boolean, or enabled with a blank IP-geolocation key | Fix the flag/key pair; restart |
| Downstream pair error naming `CHATS_*` / `INFERENCE_*` | URL without its key, key under 16 characters, or URL not `http(s)` with a host | Set the pair together or blank both; restart |
| `PADDLE_*` error | API key present but under 16 characters, environment not `sandbox`/`production`, or bad timeout | Fix the Paddle keys; restart |
| `USAGE_DAILY_LIMIT` error | Present and non-integer or negative | Set a non-negative integer (0 means unlimited); restart |
| Endpoint gate error | OTel endpoint set, license key missing or under 16 characters | Seed `NEW_RELIC_LICENSE_KEY`, or blank the endpoint; restart |
| Sample ratio error | Ratio outside `(0, 1]`, including `NaN` | Set a ratio in the interval; restart |
| Postgres connect error | No answer inside the 10s boot budget, retrying every 500ms | Start Postgres, apply migrations separately, or fix `DATABASE_URL`; restart |
| OAuth verifier error | Google JWKS could not be loaded at construction, or `GOOGLE_CLIENT_ID` blank at verifier build | Check the named cause and the cert endpoint; restart |
| Downstream/geo client error | Client construction failed for a configured URL/key pair | Fix the named config; restart |
| Region error on prod | No region resolves through the SDK default chain | Set `AWS_REGION` in the environment; restart |
| Dotenv malformed error | A line without `=` in `infra/environments/.env` | Fix the named line; restart |
| Overlap error on prod | One key seeded in both prod planes | Remove the duplicate seed, re-apply through Orbit, restart |
| Secrets or SSM fetch error on prod | Plane read failed at construction, or a `SecureString` in the SSM tree | Fix the plane through Orbit; restart |

## Configuration locations

| Target | File |
|---|---|
| Local app shell | `infra/environments/.env`, from `.env.example`, via `make run` and migrations |
| Direct `go run` dotenv plane | `infra/environments/.env` in the working directory, when present |
| Docker app | `infra/environments/.env` through compose `env_file` (endpoints overridden in compose) |
| Load rig and e2e rig | `infra/environments/.env.load`, from `.env.load.example`, via `make load-env` |
| AWS secrets stack | `infra/environments/.env`, consumed by Orbit per the `iac-config` skill |

[Back to the briefing](../SKILL.md)
