# Docker twins: local stand-ins

Use this file to run a twin or include one in a service compose file. Per-fabric contract gaps are repeated in each fabric reference; this file owns the shared mechanics.

## Twins

Standalone, network-free compose stacks. The Terraform root never touches them. Each declares no networks and no `container_name`, so services can include them without collisions; everything varying is a variable (host ports, image limits via `*_SHM_SIZE`/`*_CPU_LIMIT`/`*_MEMORY_LIMIT`).

| Twin | Compose | Host port | State | Stands in for |
|---|---|---|---|---|
| `elasticmq/` | `softwaremill/elasticmq-native:1.7.1` (+ UI) | 9324 (UI 3001) | in memory — down/up drops all messages | SQS queues + redrive |
| `mongo/` | `mongo:8.0`, `mongod --config /etc/mongod.conf` | 27017 (`MONGO_PORT`) | `mongo_data` volume | the document store (not Atlas) |
| `redis/` | `redis:8-alpine`, config-mounted | 6379 (`REDIS_PORT`) | none — down/up empties it | the shared cache |
| `postgres/` | `postgres:16-alpine`, config-mounted | 5432 (`POSTGRES_PORT`) | `postgres_data` volume | Aurora Postgres |

Port overrides: `ELASTICMQ_PORT`/`ELASTICMQ_UI_PORT`, `MONGO_PORT`, `REDIS_PORT`, `POSTGRES_PORT` — via the twin's own `.env` (`make env` in `iac/infra` seeds it from `.env.example` if missing) or the including compose file's environment.

## Run

```sh
cd iac/infra/docker/<twin>
docker compose up -d     # healthchecks gate dependents (service_healthy)
docker compose down      # volumes mongo_data/postgres_data persist; data survives
```

## Reach destinations

Services read plane-independent env keys — the same names the deployment layer fills from Terraform outputs, usable against twins locally:

| Key | Twin endpoint | Terraform counterpart |
|---|---|---|
| `QUEUE_URL` / `PAYMENTS_QUEUE_URL` | ElasticMQ `http://<host>:9324/...` | SQS `queue_urls` |
| `MONGO_URI` | `mongodb://<host>:27017/chat_db` | Atlas `connection_uris` |
| `REDIS_ENDPOINT` | `redis://<host>:6379` | ElastiCache `endpoint_urls` (`rediss://`) |
| `DATABASE_URL` | `postgresql://…@<host>:5432/users_db` | Aurora `connection_urls` |

## Known gaps vs. the plane contract

| Twin | Gap |
|---|---|
| ElasticMQ | content-based dedup on (plane: off, explicit dedup IDs); no message retention set (plane: 14 days) |
| Redis | no AUTH, no TLS (plane: TLS enforced, no AUTH token by design) |
| Mongo | plain MongoDB — no Atlas access lists, SCRAM provisioning, or SRV (plane: Atlas M0, AWS only) |
| Postgres | single-instance Postgres 16 — no Serverless v2 ACU scaling, reader replicas, or Aurora endpoints (plane: Aurora) |

Do not "fix" a gap by editing the twin to match application assumptions; the gap list is the reference.
