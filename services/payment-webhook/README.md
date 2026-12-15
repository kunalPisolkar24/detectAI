# Payment Webhook

Stateless Go/Gin gateway: verifies a Paddle delivery's HMAC signature, then forwards the body byte-for-byte to the `payment_events.fifo` SQS queue for the workers service. No database, cache, or app-side dedup. Design history: [specification/](specification/).

## Run locally

```sh
make env        # create infra/environments/.env from infra/environments/.env.example (if missing)
make queue-up   # ElasticMQ SQS emulator on :9324, UI on :3001
make run        # sources infra/environments/.env, repaints host.docker.internal → localhost, serves :8080
```

Edit `PADDLE_WEBHOOK_SECRET` in `infra/environments/.env` (≥ 16 chars, boot-enforced). A direct `go run ./cmd/api` from this directory also reads `infra/environments/.env` (path is relative to the working directory, no override var), but the template's `QUEUE_URL`/`AWS_ENDPOINT_URL_SQS` are container-shaped (`host.docker.internal`) — use `make run`, or export localhost values yourself.

```sh
curl http://localhost:8080/api/v1/health   # {"status":"ok"}
curl http://localhost:8080/api/v1/ready    # {"status":"ready"}
```

## Publish a signed webhook

Sign `<ts>:<raw-body>` with the same secret the service booted with (template default shown):

```sh
SECRET=paddle-change-me-16-chars
TS=$(date +%s)
BODY='{"event_id":"evt_001","event_type":"subscription.created","occurred_at":"2026-01-01T00:00:00Z","data":{"subscription_id":"sub_001"}}'
SIG=$(printf '%s:%s' "$TS" "$BODY" | openssl dgst -sha256 -hmac "$SECRET" | awk '{print $NF}')

curl -X POST http://localhost:8080/api/v1/webhook/paddle \
  -H "Paddle-Signature: ts=$TS;h1=$SIG" \
  -d "$BODY"
# {"status":"queued"}
```

The message lands in `payment_events.fifo` (emulator UI: `localhost:3001`), grouped under `subscription:sub_001`.

## Docker

```sh
make build
make up     # queue-up, then compose up detached (reads infra/environments/.env)
make down
```

## Load tests

One file, `infra/environments/.env.load` (template: `.env.load.example`), drives both; see [tests/load/README.md](tests/load/README.md).

```sh
make load-env
make load-test    # container rig: service + k6, isolated network
make load-e2e     # k6 only, against API_URL in .env.load
make load-down
```

## Documentation

| Document | Covers |
|----------|--------|
| [Quick Start](docs/getting-started/quickstart.md) | First run, first signed event |
| [Configuration](docs/getting-started/configuration.md) | Every env key, dev/prod planes, fail-fast rules |
| [Architecture](docs/concepts/architecture.md) | Component map, request lifecycle, boot/shutdown, Lambda target |
| [Validation](docs/concepts/validation.md) | Bounded read, signature, envelope gate, verdicts |
| [Delivery](docs/concepts/delivery.md) | SQS FIFO message shape, group ladder, DLQ |
| [Observability](docs/concepts/observability.md) | OTel gate, signals, the eight instrument names |
| [HTTP API](docs/reference/http-api.md) | Endpoints, headers, every status code and body |
| [Make Commands](docs/reference/make.md) | Every make target |
| [Testing](docs/guides/testing.md) | Unit, integration, load suites |
| [Secrets](docs/guides/secrets.md) | Where credentials live, Orbit provisioning, rotation |

`make help` prints the raw command index.

## Request path

```mermaid
graph LR
    START(["start"]) --> REQ["paddle delivery<br/>+ Paddle-Signature"]

    subgraph PIPE["one webhook through the service"]
        ING["ingress<br/>bounded read · HMAC verify · envelope gate"] --> SHAPE["queue<br/>parse metadata · group ladder · shape"]
        SHAPE --> PUB["publish<br/>one SendMessage, publish budget (5 s default)"]
    end

    REQ --> ING
    PUB --> OK["200: queued"] --> END(["end"])
    PIPE -.->|"typed verdicts<br/>400 · 401 · 413 · 422 · 503"| END
    CFG["config<br/>boot only"] -.->|resolves settings| PIPE
    OBS["observability<br/>signals out"] -.->|instruments| PIPE
```

Config resolves once at boot; observability only emits signals. Neither serves a request directly.

## Project structure

```text
services/payment-webhook/
├── cmd/
│   ├── api/main.go          boot entry point (internal/app/boot)
│   └── healthcheck/main.go  TCP-dial probe for compose healthchecks
├── internal/
│   ├── app/boot/            composition root: config → publisher → observability → serve
│   ├── app/server/          serve until SIGINT/SIGTERM, drain in-flight requests
│   ├── router/              gin engine, /api/v1 routes, read-bound clamp
│   ├── handlers/paddle/     ingress face; handlers/probes/ = health + ready
│   ├── platform/validator/  bounded read, Paddle HMAC verifier, envelope gate
│   ├── platform/events/     the one Paddle metadata parse
│   ├── platform/queue/      message shaping, group ladder, SQS adapter
│   ├── platform/observability/  OTel facade (otel/ wired build, adapters/ providers, null boot)
│   └── config/              typed Config, Resolve, dev/prod planes (adapters/, factories/, planes/)
├── infra/                   env templates (.env.example, .env.load.example) and compose files
├── tests/                   unit + integration + load (k6)
├── specification/           design history
└── docs/                    documentation (this README is the index)
```

## Quick reference

```sh
make env && make queue-up && make run   # local dev with the SQS emulator
make build && make up                   # docker
make test                               # full go suite (unit + integration)
make load-env && make load-test         # k6 load rig
```
