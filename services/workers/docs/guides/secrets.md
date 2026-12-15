# Secrets

Two keys in Secrets Manager, the rest plain SSM parameters. The split is declared in repo-root `orbit.yaml`, component `workers-secrets` (stack `workers`). Boot reading: [Configuration](../getting-started/configuration.md).

## The split

| Store | Keys | Rule |
|-------|------|------|
| Secrets Manager blob `detectai/workers/secrets` | `USERS_API_KEY`, `NEW_RELIC_LICENSE_KEY` | each ≥ 16 chars; never echoed |
| SSM `/detectai/workers/` | `PORT`, `DRAIN_TIMEOUT`, `USERS_BASE_URL`, `PAYMENTS_QUEUE_URL`, `PAYMENTS_QUEUE_ARN`, `POLL_WAIT`, `POLL_BATCH_SIZE`, `INGEST_TIMEOUT`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`, `OTEL_TRACE_SAMPLE_RATIO` | plain `String` only; `SecureString` is refused at boot (`OTEL_*` are `optional_keys`) |

`USERS_API_KEY` must equal the users service `API_KEY` — same value, two planes.

`OTEL_EXPORTER_OTLP_ENDPOINT` lives in SSM but requires the license key: set it without a ≥16-char `NEW_RELIC_LICENSE_KEY` and the boot fails (`required_with` rule in `orbit.yaml`).

A key seeded into **both** stores fails the boot — the planes are disjoint by contract; an overlap is a provisioning bug, not a preference.

### Known gap: `PADDLE_ENVIRONMENT` is not seeded

`PADDLE_ENVIRONMENT` is read by `Resolve` but is in neither store's key list in `orbit.yaml`, so the prod plane cannot set it: it always resolves the `sandbox` default. A production deployment needs the key added to the SSM list in `orbit.yaml` (component `workers-secrets`) — that file is outside this service's tree. Until then, `production` mode is dev-plane only.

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

`infra/environments/.env` (from `make env`) ships placeholders (`USERS_API_KEY=local-dev-api-key-16-chars`, `NEW_RELIC_LICENSE_KEY=dummy-dev-license-key`) — both pass the 16-char floor but must not face anything real; `make env` never overwrites an existing file. `USERS_BASE_URL`/`PAYMENTS_QUEUE_URL` are container-shaped (`host.docker.internal`); `make run` repaints them to `localhost` for host runs. AWS endpoint overrides point at floci (`:4566`) so the prod plane can be exercised locally. Commit templates only — never a real `.env` (gitignored).

## Provisioning (Orbit, never bare terraform)

Driven from `tools/orbit` against the shared config stack in `iac/config/terraform`. `--plane floci|aws` selects the target (default `floci`); component `workers-secrets` (stack `workers`, both planes).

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
go run ./cmd/orbit apply --plane floci workers-secrets
go run ./cmd/orbit verify --plane floci workers-secrets
```

Values come from `services/workers/infra/environments/.env` (declared as the stack's `values` file in `orbit.yaml`); edit that file, then re-apply. There are no secrets make targets. The error hints in the prod config code name this Orbit command.

## See also

- [Configuration](../getting-started/configuration.md) · [Make Commands](../reference/make.md)
