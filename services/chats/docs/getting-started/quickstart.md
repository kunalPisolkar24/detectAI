# Quick Start

`make env` → `make db-up cache-up` → `make run`, then one RPC. Service root: `services/chats/`.

## Steps

1. **Create the env file** (copies `infra/environments/.env.example` → `infra/environments/.env` if missing; never overwrites):

   ```sh
   make env
   ```

2. **Set a real `API_KEY`** (≥ 16 chars; the placeholder passes the floor but must not face anything real):

   ```ini
   API_KEY=my-secret-key-16-chars-min
   ```

3. **Start local MongoDB + Redis** (ports from `iac/infra/docker/*/.env`; a running instance is left untouched):

   ```sh
   make db-up cache-up
   ```

   `make run` repaints `host.docker.internal` to `localhost` in the sourced env values, so the same file drives host runs and containers.

4. **Run** on `:8091` (HTTP/1.1 + H2C):

   ```sh
   make run
   ```

5. **Verify** (probes need no credentials):

   ```sh
   curl http://localhost:8091/api/v1/health   # {"status":"ok"}
   curl http://localhost:8091/api/v1/ready    # {"status":"ready"}
   ```

   `/ready` pings MongoDB within 2 s; unreachable → 503 `{"status":"database unreachable"}`.

6. **First RPC** (reflection is mounted — no schema file):

   ```sh
   grpcurl -plaintext \
     -H "x-api-key: local-dev-api-key-16-chars" \
     -H "x-user-id: user-1" \
     -d '{"initial_message":"hello"}' \
     localhost:8091 chats.v1.ChatService/CreateChat
   ```

   Or Connect JSON on HTTP/1.1:

   ```sh
   curl -X POST http://localhost:8091/chats.v1.ChatService/CreateChat \
     -H "Content-Type: application/json" \
     -H "Connect-Protocol-Version: 1" \
     -H "x-api-key: local-dev-api-key-16-chars" \
     -H "x-user-id: user-1" \
     -d '{"initial_message":"hello"}'
   ```

   Both return a `Chat` with server-generated id and title = the initial message (trimmed, ≤ 200 runes). `x-user-id` is the owner; the api key makes it trustworthy — [RPC API](../reference/rpc-api.md). Where credentials live properly: [Secrets](../guides/secrets.md).

## First-run path

```mermaid
graph LR
    START(["start"]) --> ENV["make env<br/>creates infra/environments/.env"]
    ENV --> KEY["edit API_KEY<br/>minimum 16 characters"]
    KEY --> DB["make db-up cache-up<br/>MongoDB + Redis"]
    DB --> RUN["make run<br/>gin on :8091, H2C + HTTP/1.1"]
    RUN --> PROBE["curl health + ready"]
    PROBE --> RPC["grpcurl CreateChat<br/>with key + user id"]
    RPC --> END(["end: a chat is stored"])
```

## Docker instead

```sh
make build
make up     # db-up, cache-up, then compose up detached
curl http://localhost:8091/api/v1/health
make down
```

Compose reads `infra/environments/.env` via `env_file` — same config both ways.

## Handy commands

| Command | What it does |
|---------|--------------|
| `make help` | full command index |
| `make test` | full Go suite |
| `make logs` | follow docker logs |
| `make down` | stop the docker stack |

## See also

- [Configuration](configuration.md) — every key, defaults, fail-fast rules
- [Architecture](../concepts/architecture.md) · [RPC API](../reference/rpc-api.md)
