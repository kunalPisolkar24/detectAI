# Secrets

Three keys in Secrets Manager, the rest plain SSM parameters. The split is declared in repo-root `orbit.yaml`, component `chats-secrets`. Boot reading: [Configuration](../getting-started/configuration.md).

## The split

| Store | Keys | Rule |
|-------|------|------|
| Secrets Manager blob `detectai/chats/secrets` | `API_KEY`, `MONGO_URI`, `NEW_RELIC_LICENSE_KEY` | each ≥ 16 chars; never echoed |
| SSM `/detectai/chats/` | `PORT`, `DRAIN_TIMEOUT`, `MONGO_DATABASE`, `REDIS_ENDPOINT`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`, `OTEL_TRACE_SAMPLE_RATIO`, `RATE_LIMIT_READ_MAX`, `RATE_LIMIT_CREATE_MAX`, `RATE_LIMIT_WRITE_MAX`, `LOCK_TTL` | plain `String` only; `SecureString` is refused at boot |

`OTEL_EXPORTER_OTLP_ENDPOINT` lives in SSM but requires the license key: set it without a ≥16-char `NEW_RELIC_LICENSE_KEY` and the boot fails (`required_with` rule in `orbit.yaml`).

A key seeded into **both** stores fails the boot — the planes are disjoint by contract; an overlap is a provisioning bug, not a preference.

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

`infra/environments/.env` (from `make env`) ships placeholders for the credential keys — replace before anything real listens; `make env` never overwrites an existing file. `MONGO_URI`/`REDIS_ENDPOINT` are container-shaped (`host.docker.internal`); `make run` repaints them to `localhost` for host runs. AWS endpoint overrides point at floci (`:4566`) so the prod plane can be exercised locally. Commit templates only — never a real `.env`.

## Provisioning (Orbit, never bare terraform)

Driven from `tools/orbit` against the shared config stack in `iac/config/terraform`. `--plane floci|aws` selects the target (default `floci`); component `chats-secrets` (stack `chats`, both planes).

| Verb | What it does |
|------|--------------|
| `check` | validate values files, preview the plane — no terraform (`--plane` only, no target) |
| `plan` | terraform plan against the selected plane |
| `apply` | apply, then verify seeded keys — auto on floci, `--yes` required on real AWS |
| `verify` | read the live plane, compare by length + fingerprint only (values never printed) |
| `destroy --yes` | destroy seeded resources (`--purge-state`, `--drop-seeder`, `--force-delete` extend teardown) |
| `session clear` / `session refresh` | drop or re-mint this service's cached seeder session |
| `state status` | ledger + local snapshots for the stack |
| `drop-seeder --yes` | detach the seeder policy, delete the role |

```sh
cd tools/orbit
go run ./cmd/orbit check --plane floci
go run ./cmd/orbit apply --plane floci chats-secrets
go run ./cmd/orbit verify --plane floci chats-secrets
```

There are no secrets make targets. The error hints in the prod config code name this Orbit command.

## See also

- [Configuration](../getting-started/configuration.md) · [Make Commands](../reference/make.md)
