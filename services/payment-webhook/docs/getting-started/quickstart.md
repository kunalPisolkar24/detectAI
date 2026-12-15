# Quick Start

Local loop: `make env` → `make queue-up` → `make run` → probes → one signed webhook. All commands run from `services/payment-webhook/`.

## Steps

1. **Create the env file** (copies the template only if missing):

   ```sh
   make env
   ```

2. **Set the webhook secret** in `infra/environments/.env` — boot requires ≥ 16 characters (the template placeholder passes legally; replace it for anything real). Paddle's dashboard signs with this same string; see [Secrets](../guides/secrets.md).

   ```ini
   PADDLE_WEBHOOK_SECRET=my-secret-16-chars-min
   ```

3. **Start the SQS emulator** — ElasticMQ on :9324, UI on :3001:

   ```sh
   make queue-up
   ```

   `QUEUE_URL`/`AWS_ENDPOINT_URL_SQS` in the template are container-shaped (`host.docker.internal:9324`).

4. **Run** — sources `.env`, repaints both URLs to `localhost`, serves :8080:

   ```sh
   make run
   ```

   A direct `go run ./cmd/api` skips the repaint (and the sourcing — it reads `infra/environments/.env` itself, working-directory relative). On a host without `host.docker.internal` resolving, export localhost URLs first or just use `make run`.

5. **Probes** (no signature needed):

   ```sh
   curl http://localhost:8080/api/v1/health
   # {"status":"ok"}
   curl http://localhost:8080/api/v1/ready
   # {"status":"ready"}
   ```

6. **Publish a signed webhook** — sign `<ts>:<raw-body>` with the secret from step 2 (template default shown):

   ```sh
   SECRET=paddle-change-me-16-chars
   TS=$(date +%s)
   BODY='{"event_id":"evt_001","event_type":"subscription.created","occurred_at":"2026-01-01T00:00:00Z","data":{"subscription_id":"sub_001"}}'
   SIG=$(printf '%s:%s' "$TS" "$BODY" | openssl dgst -sha256 -hmac "$SECRET" | awk '{print $NF}')

   curl -X POST http://localhost:8080/api/v1/webhook/paddle \
     -H "Paddle-Signature: ts=$TS;h1=$SIG" \
     -H "Content-Type: application/json" \
     -d "$BODY"
   # {"status":"queued"}
   ```

   The emulator UI (`localhost:3001`) shows the message in `payment_events.fifo`, group `subscription:sub_001`.

## First-run path

```mermaid
graph LR
    START(["start"]) --> ENV["make env<br/>creates infra/environments/.env"]
    ENV --> KEY["edit PADDLE_WEBHOOK_SECRET<br/>minimum 16 characters"]
    KEY --> QUEUE["make queue-up<br/>SQS emulator on :9324"]
    QUEUE --> RUN["make run<br/>service on :8080"]
    RUN --> PROBE["curl health + ready"]
    PROBE --> HOOK["curl the paddle webhook<br/>with a computed signature"]
    HOOK --> END(["end: the event sits in the queue"])
```

## Docker instead

```sh
make build
make up     # queue-up, then compose up detached
curl http://localhost:8080/api/v1/health
make down
```

Compose reads `infra/environments/.env` (`env_file`); inside the container `host.docker.internal` reaches the emulator, so no repaint is needed. Full index: `make help`.

## Next

- **[Configuration](configuration.md)** — every key and failure mode
- **[Validation](../concepts/validation.md)** — why a body earns 413/400/401/422
- **[HTTP API](../reference/http-api.md)** — the full contract
- **[Make Commands](../reference/make.md)** — every target
