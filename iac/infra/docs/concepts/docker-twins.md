# Docker Twins

Four compose stacks under `iac/infra/docker/` stand in for the fabrics during local development. They are plain containers: the Terraform root never touches them, and they sit outside the governed path.

## The twins

| Directory | Image | Host port | State | Role |
|-----------|-------|-----------|-------|------|
| `elasticmq/` | `softwaremill/elasticmq-native:1.7.1` | 9324 (UI 3001) | In memory | SQS stand-in, with a web UI |
| `mongo/` | `mongo:8.0` | 27017 | `mongo_data` volume | Durable document store |
| `postgres/` | `postgres:16-alpine` | 5432 | `postgres_data` volume | Durable relational store |
| `redis/` | `redis:8-alpine` | 6379 | None | Ephemeral cache |

Each stack has a healthcheck (`wget` on ElasticMQ, `mongosh ping`, `pg_isready` on Postgres, `redis-cli ping`) and `restart: unless-stopped`. The compose files declare no networks or container names, so a service can include them in its own compose stack without collisions.

## The local map

```mermaid
graph TB
    subgraph EQ["iac/infra/docker/elasticmq"]
        E1["elasticmq :9324<br/>in-memory SQS<br/>0.25 vCPU / 192 MB"]
        E2["elasticmq-ui :3001<br/>SQS_ENDPOINT → elasticmq:9324<br/>0.25 vCPU / 128 MB"]
        CONF["elasticmq.conf<br/>queues + redrive<br/>HTTP limits"]
        E1 --> E2
        CONF --> E1
    end

    subgraph MO["iac/infra/docker/mongo"]
        M1["mongo :27017<br/>0.5 vCPU / 768 MB"]
        MOCONF["mongod.conf<br/>resource knobs"]
        VOL["mongo_data volume"]
        M1 --> VOL
        MOCONF --> M1
    end

    subgraph RE["iac/infra/docker/redis"]
        R1["redis :6379<br/>no volume<br/>0.25 vCPU / 192 MB"]
        RCONF["redis.conf<br/>memory limits"]
        RCONF --> R1
    end

    subgraph PG["iac/infra/docker/postgres"]
        P1["postgres :5432<br/>0.5 vCPU / 512 MB"]
        PGCONF["postgresql.conf<br/>resource knobs"]
        PGVOL["postgres_data volume"]
        P1 --> PGVOL
        PGCONF --> P1
    end

    E1 --> SVC["services via<br/>QUEUE_URL / AWS_ENDPOINT_URL_SQS"]
    R1 --> CACHE["services via REDIS_ENDPOINT"]
    M1 --> DB["services via<br/>MONGO_URI / MONGO_DATABASE"]
    P1 --> PDB["services via DATABASE_URL"]
```

The endpoints are environment variables on the service side, so the same binary talks to a twin locally and to a fabric on a plane ([Architecture](architecture.md)).

## One consumer, two destinations

```mermaid
sequenceDiagram
    autonumber
    participant S as service
    participant E as env keys
    participant L as local twin
    participant F as plane fabric

    S->>E: read QUEUE_URL / REDIS_ENDPOINT / MONGO_URI
    alt local endpoints
        E-->>S: localhost ports
        S->>L: read / write
        note over L: no plane, no carrier, no state bucket
    else plane endpoints
        E-->>S: queue URLs / rediss:// / mongodb+srv://
        S->>F: read / write
        note over F: credentials come from the service config plane
    end
```

## Up and down

```mermaid
graph TB
    START(["start: local development"]) --> PORTS["defaults in the twin .env files<br/>or copy an .env.example"]
    PORTS --> UP["docker compose up -d<br/>inside the twin's directory"]
    UP --> HEALTH["healthchecks go green"]
    HEALTH --> USE["services point at the localhost ports"]
    USE --> DOWN["docker compose down"]
    DOWN --> WHICH{"which twin?"}
    WHICH -->|"redis / elasticmq"| LOST["data gone:<br/>cache misses repopulate,<br/>queued messages are dropped"]
    WHICH -->|"mongo / postgres"| KEPT["mongo_data / postgres_data volumes<br/>keep the data"]
    LOST --> END(["end: twin stopped"])
    KEPT --> END
```

## ElasticMQ limits and tuning

The emulator is capped at 0.25 vCPU and 192 MB, the UI at 0.25 vCPU and 128 MB, via `deploy.resources.limits`. The keys are `ELASTICMQ_CPU_LIMIT`, `ELASTICMQ_MEMORY_LIMIT` and `ELASTICMQ_SHM_SIZE`, plus the `ELASTICMQ_UI_*` equivalents in `iac/infra/docker/elasticmq/.env`. The image is a GraalVM native binary, so there is no JVM heap flag to tune — the container limit is the effective cap.

`elasticmq.conf` bounds Pekko HTTP connections, request timeout and body size, which limits buffering inside that cap. It leaves strict SQS limits and the queue definitions alone; retention stays IaC-only. A config edit needs `docker compose restart`, and the emulator's in-memory messages are lost on recreate either way.

## MongoDB limits and tuning

The container is capped at 0.5 vCPU and 768 MB by `deploy.resources.limits`, with `MONGO_CPU_LIMIT`, `MONGO_MEMORY_LIMIT` and `MONGO_SHM_SIZE` as the keys in `iac/infra/docker/mongo/.env`. `mongod.conf` is mounted read-only and passed as `--config`; it pins the WiredTiger cache to 0.25 GB, caps incoming connections and sets `bindIp` so the published port and healthcheck keep working. MongoDB's default cache is based on host RAM, so the explicit value is necessary inside a container.

The config is read at startup, so edits need `docker compose restart`. `mongo_data` is untouched. Raising `MONGO_MEMORY_LIMIT` means raising the cache with it, leaving roughly half the cap for connections and the filesystem cache that WiredTiger also uses.

## Postgres limits and tuning

The container is capped at 0.5 vCPU and 512 MB by `deploy.resources.limits`, with `POSTGRES_CPU_LIMIT`, `POSTGRES_MEMORY_LIMIT` and `POSTGRES_SHM_SIZE` as the keys in `iac/infra/docker/postgres/.env`. `postgresql.conf` is mounted read-only and passed as `config_file`; its memory, connection, WAL, parallelism and autovacuum settings are sized for that cap.

The file also pins `data_directory`, `hba_file` and `ident_file` to the data volume, because Postgres otherwise resolves them next to the custom config file and authentication breaks. A config edit needs a container restart (`docker compose restart`); the `postgres_data` volume is untouched. Raising the memory limit means raising `shared_buffers` (about 25%) and `effective_cache_size` (about 75%) with it, or the extra memory goes unused.

## Redis limits and tuning

The container is capped at 0.25 vCPU and 192 MB by `deploy.resources.limits`, with `REDIS_CPU_LIMIT`, `REDIS_MEMORY_LIMIT` and `REDIS_SHM_SIZE` as the keys in `iac/infra/docker/redis/.env`. `redis.conf` is mounted read-only and passed to `redis-server`; it sets `maxmemory` to 96 MB, caps clients and their buffers, and reaps idle connections. It also binds all interfaces with `protected-mode no` because the twin deliberately has no AUTH.

The policy is `noeviction`: chats keeps cache, rate-limit counters and distributed locks in this instance, so writing fails loudly rather than silently evicting a live lock. Cache and limiter callers already fail open. Raising `REDIS_MEMORY_LIMIT` means raising `maxmemory` with it, leaving room for client buffers and fragmentation. Config edits need `docker compose restart`.

## Differences from the fabrics

The twins mirror the service contracts, not the Terraform resources. Know the gaps before trusting a local run:

- **ElasticMQ keeps `contentBasedDeduplication = true`** in `elasticmq.conf`; the Terraform queue sets it to `false` because producers send an explicit `MessageDeduplicationId`. Local runs do not exercise that rule.
- **ElasticMQ does not set retention** in its config — 14-day retention stays IaC-only. Its queues are in memory, so `down`/`up` drops every message.
- **Local Redis has no AUTH token and no encryption**; the fabric serves `rediss://` with a token. The cache is ephemeral either way, and `noeviction` keeps lock keys safe instead of shedding cache entries under pressure.
- **Local MongoDB has no SCRAM user or access list**; it is a plain container with a durable volume. Its 768 MB cap is fixed, while Atlas M0 is a shared, auto-managed tier.
- **There is no Atlas twin.** Use a real M0 cluster or a MongoDB container from a service's own compose stack.
- **Local Postgres has fixed limits, not Aurora ACUs.** It does not autoscale, has no read replicas or failover, and its tuning lives in a file rather than a parameter group.

## Next Steps

- **[Fabrics](fabrics.md)** — what each twin stands in for
- **[Configuration](../getting-started/configuration.md)** — the port keys and the plane switch
- **[Quick Start](../getting-started/quickstart.md)** — the governed path instead
