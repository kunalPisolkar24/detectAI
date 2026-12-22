# Cache: ElastiCache serverless Redis fabric

Use this file for `cache_clusters` ledger entries, `modules/elasticache`, and the Redis twin.

## Terraform contract

One `aws_elasticache_serverless_cache` per ledger entry. Serverless has no AUTH-token, node-type, or cluster-mode arguments.

| Contract | Value |
|---|---|
| Engine | Redis only, major version like `7` |
| Topology | serverless — no nodes, failover, or sharding to declare |
| Scaling ceilings | storage 1–5000 GB, throughput 1000–15000000 ECPU/s |
| Transport | TLS in transit enforced by serverless; no AUTH token |
| Placement | subnet/security-group IDs from `envs/.env` (plane values, not the ledger) |

Outputs: `addresses` (`host:port`), `endpoint_urls` (tokenless `rediss://`), `fabric` — keyed by cache name.

## Plane notes

Shape is the ledger; placement is plane values. Floci serves ElastiCache at the emulator endpoint (use the emulator's default subnet ID there); AWS needs real subnet IDs in `CACHE_SUBNET_IDS`.

## Docker twin

`docker/redis/` — port 6379 (`REDIS_PORT`), no volume, ephemeral: down/up empties it. Gaps vs. the contract: no AUTH, no encryption. See [docker-twins](docker-twins.md).

## Consumers

`REDIS_ENDPOINT` → chats, users. Per-service key prefixes and TTLs are service-owned; readers fail open (a cache fault never fails an RPC — that rule lives in each service skill).

## Test

`terraform/tests/elasticache.tftest.hcl` asserts a Redis 7 serverless cache with 5 GB / 5000 ECPU/s ceilings, plus queue-less and fabric-less runs.
