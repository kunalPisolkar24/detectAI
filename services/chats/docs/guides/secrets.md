# Secrets

Four credentials and one dependent key. Where they live depends on the plane; how the boot reads them is always the same — see [Configuration](../getting-started/configuration.md).

## The split

The `chats-secrets` component in repo-root `orbit.yaml` declares which keys go where. Secrets Manager holds the JSON blob `detectai/chats/secrets`; SSM holds plain parameters under `/detectai/chats/`.

| Store | Keys | Rule |
|-------|------|------|
| Secrets Manager | `API_KEY`, `MONGO_URI`, `NEW_RELIC_LICENSE_KEY` | each ≥ 16 chars; never echoed |
| SSM parameters | `PORT`, `DRAIN_TIMEOUT`, `MONGO_DATABASE`, `REDIS_ENDPOINT`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`, `OTEL_TRACE_SAMPLE_RATIO`, `RATE_LIMIT_READ_MAX`, `RATE_LIMIT_CREATE_MAX`, `RATE_LIMIT_WRITE_MAX`, `LOCK_TTL` | plain `String` only; `SecureString` refused |

`OTEL_EXPORTER_OTLP_ENDPOINT` lives in SSM but *requires* the license key: setting it without a ≥16-char `NEW_RELIC_LICENSE_KEY` fails the boot. That dependency is declared as a `required_with` rule on the `chats-secrets` component in `orbit.yaml`.

A key seeded into **both** stores fails the boot — the two sources are disjoint by contract, and an overlap is a provisioning bug, not a preference.

## How a boot reads them

```mermaid
graph TB
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev"| FILE["infra/environments/.env<br/>process env wins over the file"]
    FLICK -->|"prod"| AWS["fetch once:<br/>Secrets Manager blob + SSM tree"]
    FLICK -->|"unknown"| DIE["boot fails"] --> END(["end"])
    FILE --> CHECK{"credentials ≥ 16 chars<br/>and gate consistent?"}
    AWS --> OVERLAP{"same key in<br/>both stores?"}
    OVERLAP -->|"yes"| DUP["boot fails: overlapping keys"] --> END
    OVERLAP -->|"no"| CHECK
    CHECK -->|"no"| FAIL["boot fails: named ConfigError"] --> END
    CHECK -->|"yes"| FROZEN["frozen for the process lifetime"] --> END
```

## Local development

`infra/environments/.env` ships placeholders for all four credentials. Replace them before anything real listens; `make env` never overwrites an existing file. `MONGO_URI` and `REDIS_ENDPOINT` are written container-shaped (`host.docker.internal`) and repainted to `localhost` by `make run` for host runs. The AWS endpoint overrides point at floci (`:4566`) so the prod plane can be exercised locally.

## Provisioning

Provisioning is driven by Orbit from `tools/orbit`, against the shared config stack in `iac/config/terraform`. `--plane floci|aws` selects the target plane (default `floci`); the component is `chats-secrets` (the `chats` stack resolves to it on both planes).

| Verb | What it does |
|--------|--------------|
| `check` | validate the values files and preview the plane — no terraform (`--plane` only, no target) |
| `plan` | terraform plan against the selected plane |
| `apply` | apply, then verify the seeded keys — auto on floci, `--yes` required on real AWS |
| `verify` | read the live plane and compare by length and fingerprint only |
| `destroy --yes` | destroy the seeded resources (`--purge-state`, `--drop-seeder`, `--force-delete` extend the teardown) |
| `session clear` / `session refresh` | drop or re-mint this service's cached seeder session |
| `state status` | show the ledger and local snapshots for the stack |
| `drop-seeder --yes` | detach the seeder policy and delete the role |

```sh
cd tools/orbit
go run ./cmd/orbit check --plane floci
go run ./cmd/orbit apply --plane floci chats-secrets
go run ./cmd/orbit verify --plane floci chats-secrets
```

Values are never printed — verification reports lengths and fingerprints.

## Next Steps

- **[Configuration](../getting-started/configuration.md)** — every key and its default
- **[Make Commands](../reference/make.md)** — the full target index
