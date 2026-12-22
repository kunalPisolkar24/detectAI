# Quick Start

Local run in four steps: install → env file → key → run. Python 3.14, Poetry-managed.

```sh
make install   # poetry install
make env       # creates infra/environments/.env from .env.example if missing
```

Edit `API_KEY` in `infra/environments/.env` — boot requires ≥ 16 characters. The example placeholder passes the floor; replace it anyway.

```sh
make run
```

`make run` reads `infra/environments/.env` by default (`DOTENV_PATH` overrides). Details: [Configuration](configuration.md).

## Verify, then extract

```sh
curl http://localhost:8000/api/v1/health
# {"status":"ok"}
curl http://localhost:8000/api/v1/ready
# {"status":"ready"}
curl -X POST http://localhost:8000/api/v1/extract \
  -H "x-api-key: my-secret-key-16-chars-min" \
  -F "file=@./a-document.pdf"
# 200: {"filename":"a-document.pdf","content_type":"application/pdf",
#       "text_length":15234,"text":"…","truncated":false}
```

Probes need no key. Extract needs `x-api-key` — the only credential carrier. Full contract: [HTTP API](../reference/http-api.md).

```mermaid
graph LR
    START(["start"]) --> INST["make install<br/>poetry dependencies"]
    INST --> ENV["make env<br/>creates infra/environments/.env"]
    ENV --> KEY["edit API_KEY<br/>minimum 16 characters"]
    KEY --> RUN["make run<br/>uvicorn on :8000"]
    RUN --> PROBE["curl health + ready"]
    PROBE --> TRY["curl /api/v1/extract<br/>with a PDF, DOCX or TXT"]
    TRY --> END(["end: text extracted"])
```

## Docker instead

Needs `infra/environments/.env` to exist (`make env` first) — compose passes it to the container as env.

```sh
make build
PORT=8000 make up     # shell PORT wins over the env file's
curl http://localhost:8000/api/v1/health
make down
```

No hot reload in Docker. Credential rules: [Secrets](../guides/secrets.md).

## Handy commands

| Command | Does |
|---------|------|
| `make help` | full command index |
| `make test` | unit + integration |
| `make logs` | follow docker logs |
| `make down` | stop the docker stack |

Next: [Configuration](configuration.md) · [Testing](../guides/testing.md) · [HTTP API](../reference/http-api.md).
