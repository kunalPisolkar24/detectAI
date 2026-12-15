# Quick Start

`make env` → `make db-up cache-up` → `make migrate-up` → `make run`, then one RPC. Service root: `services/users/`. Boot refuses until Postgres is migrated and Redis answers — schema is never auto-applied.

## Steps

1. **Create the env file** (copies `infra/environments/.env.example` → `infra/environments/.env` if missing; never overwrites):

   ```sh
   make env
   ```

2. **Check the credential** (`API_KEY` needs ≥ 16 chars; the template placeholder passes the floor but must not face anything real). The template is already localhost-shaped (`DATABASE_URL` → `localhost:5432`, `REDIS_ENDPOINT` → `localhost:6379`), so no repainting is needed for host runs.

3. **Start local Postgres + Redis** (ports from `iac/infra/docker/*/.env`; a running instance is left untouched):

   ```sh
   make db-up cache-up
   ```

4. **Apply the schema** (once, and after every new migration):

   ```sh
   make migrate-install   # pinned golang-migrate CLI v4.20.1, once per machine
   make migrate-up        # database/migrations/*.up.sql against infra/environments/.env
   ```

   No host CLI? `make migrate-up-image` builds the image and runs its bundled `/app/migrate` against the same local stack. Migrations are paired up/down files (`000001`–`000010`); expand/contract only — [Data Model](../concepts/data-model.md).

5. **Run** on `:8090` (HTTP/1.1 only — no h2c, no reflection):

   ```sh
   make run
   ```

6. **Verify** (probes need no credentials):

   ```sh
   curl http://localhost:8090/api/v1/health   # {"status":"ok"}
   curl http://localhost:8090/api/v1/ready    # {"status":"ready"}
   ```

   `/ready` pings Postgres within 2 s; unreachable → 503 `{"status":"database unreachable"}`.

7. **First RPC** — register (Connect JSON over HTTP/1.1), then use the returned `session_id` as `X-Session-Id`:

   ```sh
   curl -s -X POST http://localhost:8090/users.v1.AuthService/Register \
     -H "Content-Type: application/json" -H "Connect-Protocol-Version: 1" \
     -H "x-api-key: local-dev-api-key-16-chars" \
     -d '{"email":"ada@example.com","password":"correct horse battery staple","first_name":"Ada","last_name":"Lovelace"}'
   # {"session_id":"<uuid>","user":{...}}

   curl -s -X POST http://localhost:8090/users.v1.UserService/GetMe \
     -H "Content-Type: application/json" -H "Connect-Protocol-Version: 1" \
     -H "x-api-key: local-dev-api-key-16-chars" -H "X-Session-Id: <session_id>" -d '{}'
   ```

   Identity is never in the body: the session id resolves to the user server-side. `AuthService` needs only the API key; 27 procedures also need the session — [RPC API](../reference/rpc-api.md). Where credentials live properly: [Secrets](../guides/secrets.md).

## First-run path

```mermaid
graph LR
    START(["start: fresh clone"]) --> ENV["make env<br/>creates infra/environments/.env"]
    ENV --> DB["make db-up cache-up<br/>Postgres + Redis twins"]
    DB --> MIG["make migrate-install<br/>then migrate-up"]
    MIG --> RUN["make run<br/>HTTP/1.1 on :8090"]
    RUN --> PROBE["curl health + ready"]
    PROBE --> RPC["Register, then GetMe<br/>with X-Session-Id"]
    RPC --> END(["end: an authenticated user is served"])
```

## Docker instead

```sh
make build
make up     # db-up, cache-up, migrate-up, then compose up detached
curl http://localhost:8090/api/v1/health
make down
```

`make up` drives `infra/compose/compose.yml`, which reads `infra/environments/.env` via `env_file` and overrides `DATABASE_URL`/`REDIS_ENDPOINT` to `host.docker.internal` for containers — [Infrastructure](../guides/infrastructure.md).

## Handy commands

| Command | What it does |
|---------|--------------|
| `make help` | full command index |
| `make migrate-version` | current schema version |
| `make test` | full Go suite |
| `make logs` | follow docker logs |
| `make down` | stop the docker stack |

## See also

- [Configuration](configuration.md) — every key, defaults, fail-fast rules
- [Architecture](../concepts/architecture.md) · [RPC API](../reference/rpc-api.md)
