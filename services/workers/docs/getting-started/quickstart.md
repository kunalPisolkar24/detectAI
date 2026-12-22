# Quick Start

`make env` → start ElasticMQ + users → `make run`, then one queued message. Service root: `services/workers/`. Probes verify the process without any downstream; ingestion needs both.

## Steps

1. **Create the env file** (copies `infra/environments/.env.example` → `infra/environments/.env` if missing; never overwrites):

   ```sh
   make env
   ```

2. **Check the mandatory values** (template ships working local placeholders; replace anything real):

   | Key | Template value | Role |
   |---|---|---|
   | `USERS_API_KEY` | `local-dev-api-key-16-chars` | must equal the users service `API_KEY` |
   | `USERS_BASE_URL` | `http://host.docker.internal:8090` | users service; `make run` repaints it to `localhost` |
   | `PAYMENTS_QUEUE_URL` | `http://host.docker.internal:9324/000000000000/payment_events.fifo` | ElasticMQ queue |
   | `PAYMENTS_QUEUE_ARN` | `arn:aws:sqs:ap-southeast-2:000000000000:payment_events.fifo` | Lambda routing key (unused by the dev poller) |

   Every key and its failure mode: [Configuration](configuration.md).

3. **Start the ElasticMQ twin and users** (workers polls the queue and calls users; neither is needed for the probes to answer):

   ```sh
   docker compose -f ../../iac/infra/docker/elasticmq/compose.yml up -d   # from services/workers/; SQS emulator :9324, UI :3001
   ```

   Users: from `services/users/`, `make env && make run` (or its docker stack). Details: [Infrastructure](../guides/infrastructure.md).

4. **Run** service mode on `:8096`:

   ```sh
   make run
   ```

5. **Verify the probes** (200 whenever the process serves HTTP — they check nothing, not even the queue):

   ```sh
   curl http://localhost:8096/api/v1/health   # {"status":"ok"}
   curl http://localhost:8096/api/v1/ready    # {"status":"ready"}
   ```

6. **Verify end-to-end** — publish one FIFO message to the emulator (AWS CLI; group + dedup ids are mandatory on FIFO queues):

   ```sh
   aws --endpoint-url http://localhost:9324 sqs send-message \
     --queue-url http://localhost:9324/000000000000/payment_events.fifo \
     --message-body '{"event_id":"evt_quickstart","event_type":"ping","occurred_at":"2026-01-01T00:00:00Z","data":{}}' \
     --message-attributes '{"event_id":{"DataType":"String","StringValue":"evt_quickstart"},"event_type":{"DataType":"String","StringValue":"ping"},"occurred_at":{"DataType":"String","StringValue":"2026-01-01T00:00:00Z"},"source":{"DataType":"String","StringValue":"paddle"}}' \
     --message-group-id default \
     --message-deduplication-id evt_quickstart
   ```

   The poller receives it, ingests it into users, and deletes it. Watch the `batch completed` log line (`succeeded:1, failed:0`).

## First-run path

```mermaid
graph LR
    START(["start"]) --> ENV["make env<br/>creates infra/environments/.env"]
    ENV --> STACK["ElasticMQ :9324 + users :8090 up"]
    STACK --> RUN["make run<br/>service mode on :8096"]
    RUN --> PROBE["curl health + ready"]
    PROBE --> MSG["send one FIFO message<br/>to payment_events.fifo"]
    MSG --> INGEST["poller → processor →<br/>IngestEvent → delete"]
    INGEST --> END(["end: stored in users, acked"])
```

## Docker instead

```sh
make docker-build
make docker-up     # compose up --wait; healthcheck hits /api/v1/ready
curl http://localhost:8096/api/v1/health
make docker-down
```

Compose reads `infra/environments/.env` via `env_file` (`host.docker.internal` URLs stay as-is inside the container). ElasticMQ and users are not in this compose file — start them separately.

## Handy commands

| Command | What it does |
|---------|--------------|
| `make help` | full command index |
| `make test` | full Go suite |
| `make coverage-check` | coverage gate (95%) |
| `make docker-down` | stop the container |

## See also

- [Configuration](configuration.md) — every key, defaults, fail-fast rules
- [Architecture](../concepts/architecture.md) · [Queue and Users Contract](../reference/queue-and-users-contract.md)
