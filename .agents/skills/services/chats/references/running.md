# Running: local loop, Docker, probes, and refused boots

Use this file to run the service and diagnose a refused boot. Run every command from `services/chats/`. Restart after every env edit. Config resolves once per boot.

## Local loop

- `make env` creates `infra/environments/.env` from `infra/environments/.env.example` only when the file is missing. It never overwrites an existing file.
- Set a real `API_KEY` of at least 16 characters in `infra/environments/.env` after `make env`. `MONGO_URI`, `REDIS_ENDPOINT`, and the AWS endpoint overrides in the template are container-shaped.
- `make db-up` starts the shared local MongoDB stack and `make cache-up` starts the shared local Redis stack. A running instance stays untouched; `db-down` keeps the Mongo volume and `cache-down` drops the ephemeral cache.
- `make run` sources `infra/environments/.env` into the shell, repaints `host.docker.internal` to `localhost` in `MONGO_URI`, `REDIS_ENDPOINT`, and both AWS endpoint overrides, and runs `go run ./cmd/api`. The repaint lets one env file serve host runs and containers.
- A direct `go run ./cmd/api` from the service root reads `infra/environments/.env` when present. See [config](config.md) for the default path rule.

## First checks

- `GET /api/v1/health` returns `{"status":"ok"}` with no identity header.
- `GET /api/v1/ready` returns `{"status":"ready"}` when MongoDB answers a ping within 2s, and 503 `{"status":"database unreachable"}` when it does not. Neither probe checks Redis or telemetry.
- An RPC needs `x-api-key` and `x-user-id` headers. Reflection is mounted unauthenticated, so a gRPC client can list `chats.v1.ChatService` with no schema file. See [api](api.md) for the contract.

## Docker

- `make build` builds image `detectai-chats` from the service `Dockerfile`: a static binary plus the healthcheck binary on a distroless nonroot base, serving on 8090.
- `make up` runs `db-up` and `cache-up` first, then compose up detached, then prints `ps`.
- Compose reads `infra/environments/.env` as the service env file when present and the example file otherwise. The same file seeds local runs, containers, and Orbit seeding.
- Compose pins the in-container `PORT` to 8090 and maps `${PORT:-8090}` on the host to container port 8090. Changing env `PORT` moves the host port only.
- `make logs` follows the `chats` service. `make down` stops the service stack and leaves the datastores running. `make clean` removes the service stack and both datastore stacks with the Mongo volume.

## Probes at runtime

- The compose healthcheck runs `/app/healthcheck`: an HTTP GET to `127.0.0.1:$PORT/api/v1/ready` (`PORT` from the environment, default 8090) with a 3-second timeout, exit 1 on any non-200 or dial failure. The binary sends a real HTTP request; it is not a TCP dial.
- Treat the HTTP probes and the healthcheck binary as one signal chain: the binary proves the ready handler answers, which proves the router serves and MongoDB answered.
- The image carries no Lambda web-adapter front door. The same binary runs under compose and as the deployed container.

## Refused boots

| Refusal | Cause | Fix |
|---|---|---|
| Flick error naming `ENV_TYPE` | Value is neither unset, `dev`, nor `prod` | Set `ENV_TYPE=dev` or `ENV_TYPE=prod`; restart |
| `PORT` error | Present `PORT` blank, non-numeric, or outside 1–65535 | Set a valid port or remove the key; restart |
| `API_KEY` error | Missing, or under 16 characters after trim | Seed a value of 16 or more characters; restart |
| `MONGO_URI` error | Missing, or not `mongodb://` / `mongodb+srv://` shaped | Seed a MongoDB URI; restart |
| `REDIS_ENDPOINT` error | Missing, wrong scheme, or unparsable by the Redis client | Seed a `redis://` or `rediss://` endpoint; restart |
| Rate-limit error | A max present but non-integer or non-positive | Set a positive integer or blank the key; restart |
| `LOCK_TTL` error | Unparsable, non-positive, or not above the 5s selection timeout plus 1s | Set a duration above 6s; restart |
| Endpoint gate error | OTel endpoint set, license key missing or under 16 characters | Seed `NEW_RELIC_LICENSE_KEY`, or blank the endpoint; restart |
| Sample ratio error | Ratio outside `(0, 1]`, including `NaN` | Set a ratio in the interval; restart |
| Mongo connect error | No answer inside the 10s boot budget, retrying every 500ms | Start MongoDB or fix `MONGO_URI`; restart |
| Region error on prod | No region resolves through the SDK default chain | Set `AWS_REGION` in the environment; restart |
| Dotenv malformed error | A line without `=` in `infra/environments/.env` | Fix the named line; restart |
| Overlap error on prod | One key seeded in both prod planes | Remove the duplicate seed, re-apply through Orbit, restart |
| Secrets or SSM fetch error on prod | Plane read failed at construction, or a `SecureString` in the SSM tree | Fix the plane through Orbit; restart |

## Configuration locations

| Target | File |
|---|---|
| Local app shell | `infra/environments/.env`, from `.env.example`, via `make run` |
| Direct `go run` dotenv plane | `infra/environments/.env` in the working directory, when present |
| Docker app | `infra/environments/.env` through compose `env_file` |
| Load rig and e2e rig | `infra/environments/.env.load`, from `.env.load.example` |
| AWS secrets stack | `infra/environments/.env`, consumed by Orbit per the `iac-config` skill |

[Back to the briefing](../SKILL.md)
