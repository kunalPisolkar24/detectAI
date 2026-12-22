# infra — the shared fabrics as code

This directory holds the Terraform root for the infrastructure the services
share — full documentation in [docs/](docs/README.md). There is no committed
declaration and no plane verb here: a driver (Orbit, wiring pending) supplies
four ledger maps as Terraform variables — `queues` for SQS, `cache_clusters`
for the shared Redis cache, `atlas_clusters` for a MongoDB Atlas Free (M0)
cluster, and `db_clusters` for Aurora PostgreSQL. Each map is optional — a
fabric is planned only when its map is non-empty, so any combination can be
stood up from the same stack.

The queue ledger carries the payment-webhook contract from
`services/payment-webhook/specification/messaging.md` — `payment_events.fifo`
with a 300s visibility timeout, 14-day retention, and a redrive into
`payment_events_dlq.fifo` after 5 failed receives. Redrive targets must be
terminal; DLQ chains are not modeled.

The cache ledger carries the contract in
`services/chats/specification/references/cache.md`: one shared ElastiCache
Serverless Redis cache per environment, with TLS in transit and no AUTH token.
Consumers isolate their keys with per-service prefixes (`web:`, `chats:`,
`worker:`, `inference:`); every key has a TTL, and readers fail open to the
source store. Cache shape (name, engine, major version, usage limits) is in
the ledger map; VPC placement is plane-specific values in `envs/.env`.

The Atlas ledger pins one cluster to the `M0` Free tier on AWS-backed Atlas
regions. Atlas has no emulator and is AWS-only: the driver sends an empty
Atlas map on Floci, so no cluster is planned there and no API is called. The
Atlas API keys, project ID, SCRAM user, password, and explicit IPv4/IPv6
access-list CIDRs are plane values in `envs/.env`, never committed. The stack
exposes a sensitive `mongodb+srv://` connection URI for chats' `MONGO_URI`
(plus a `mongodb://` fallback). Atlas is for dev/demo only: Free tier is
shared, ~512 MB, has no backups or private endpoints, and there is one free
cluster per account.

Services stay endpoint-agnostic: `QUEUE_URL` / `AWS_ENDPOINT_URL_SQS`,
`REDIS_ENDPOINT`, and `MONGO_URI` / `MONGO_DATABASE` decide
which twin they talk to — the compose files under `iac/infra/docker` in local
dev, these fabrics on Floci or real AWS. Queue, cache and Atlas names are each
ledger's identity; two fabrics may not share a name within their own ledger.

## Start here

```bash
cd iac/infra

make env                    # create envs/.env from .env.example (never overwrites)
make fmt init validate test # offline gate: format, validate, mocked tests — no plane
```

Plane runs (plan/apply/destroy) happen driver-side once the Orbit wiring
lands; this directory carries only the offline gate. The backend is partial
on purpose — the driver always passes the plane's backend file at `init`,
never a bare one.

## Layout

```text
infra/
├── terraform/          the terraform root the driver feeds
│   ├── modules/queues/       the SQS fabric
│   ├── modules/elasticache/  the shared Redis fabric
│   ├── modules/atlas/        the MongoDB Atlas Free fabric
│   └── tests/                mocked contract tests for all fabrics, plus standalone cases
├── envs/.env           the values file (gitignored; .env.example is the template)
├── Makefile            the offline gate: env (envs/.env + docker twin .env files), fmt, init, validate, test
└── docker/             the local service twins (ElasticMQ, Redis) — this root never touches them
```

The offline gate never needs a plane: `terraform test` runs provider mocks and
asserts each fabric's contract, including queue-only, cache-only, Atlas-only,
an empty Atlas ledger, and empty runs.
