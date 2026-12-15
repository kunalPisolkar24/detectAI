# Secrets

The split is declared in repo-root `orbit.yaml`, component `users-secrets` (stack `users`), and the code reads it back through the prod plane. Boot reading: [Configuration](../getting-started/configuration.md).

## The split

| Store | Keys (as declared in `orbit.yaml`) | Rule |
|-------|------------------------------------|------|
| Secrets Manager blob `detectai/users/secrets` | `API_KEY`, `DATABASE_URL`, `TOKEN_SIGNING_KEY`, `IPGEOLOCATION_API_KEY`, `CHATS_API_KEY`, `INFERENCE_API_KEY`, `PADDLE_API_KEY`, `NEW_RELIC_LICENSE_KEY` | each ≥ 16 chars (`TOKEN_SIGNING_KEY` ≥ 43); `IPGEOLOCATION_API_KEY` is the one optional key; never echoed |
| SSM `/detectai/users/` | `GOOGLE_CLIENT_ID`, `PORT`, `DRAIN_TIMEOUT`, `REDIS_ENDPOINT`, `ACCESS_TOKEN_TTL`, `REFRESH_TOKEN_TTL`, `QUERY_TIMEOUT`, `LOCK_TTL`, `RATE_LIMIT_READ_MAX`, `RATE_LIMIT_WRITE_MAX`, `GEO_TRACKING_ENABLED`, `CHATS_URL`, `INFERENCE_URL`, `CHATS_TIMEOUT`, `INFERENCE_TIMEOUT`, `USAGE_DAILY_LIMIT`, plus the four `OTEL_*` keys | plain `String` only; `SecureString` is refused at boot |

Where the code's error messages point matches this split: `DATABASE_URL` and `API_KEY` say "secrets plane", `REDIS_ENDPOINT` and `GOOGLE_CLIENT_ID` say "SSM plane".

Two declared/code mismatches to know (orbit.yaml is outside this service's tree; flagged, not fixed here):

- **Declared but never read by the code:** `TOKEN_SIGNING_KEY` (blob), `ACCESS_TOKEN_TTL` and `REFRESH_TOKEN_TTL` (SSM). Sessions are Postgres rows — there is no token signing or refresh TTL in the service.
- **Read by the code but not in the declared SSM list:** `SESSION_TTL`, `SESSION_MAX_LIFETIME`, `PADDLE_ENVIRONMENT`, `PADDLE_TIMEOUT`. Unseeded, they take code defaults (168h/336h sessions, `sandbox`, 10s) — so a prod premium environment cannot be selected through this component today.

`OTEL_EXPORTER_OTLP_ENDPOINT` lives in SSM but requires the license key: set it without a ≥16-char `NEW_RELIC_LICENSE_KEY` and the boot fails.

A key seeded into **both** stores fails the boot — the planes are disjoint by contract; an overlap is a provisioning bug, not a preference.

## How a boot reads them

```mermaid
graph TB
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev"| FILE["infra/environments/.env<br/>process env wins over the file"]
    FLICK -->|"prod"| AWS["fetch once:<br/>Secrets Manager blob + SSM tree"]
    FLICK -->|"unknown"| DIE["boot fails"] --> END(["end: boot refused or config frozen"])
    FILE --> CHECK{"credentials ≥ 16 chars<br/>and gate consistent?"}
    AWS --> OVERLAP{"same key in<br/>both stores?"}
    OVERLAP -->|"yes"| DUP["boot fails: overlapping keys"] --> END
    OVERLAP -->|"no"| CHECK
    CHECK -->|"no"| FAIL["boot fails: named ConfigError"] --> END
    CHECK -->|"yes"| FROZEN["frozen for the process lifetime"] --> END
```

## Local development

`infra/environments/.env` (from `make env`) ships placeholders for the credential keys — replace before anything real listens; `make env` never overwrites an existing file. `DATABASE_URL`/`REDIS_ENDPOINT` in the template are `localhost` URLs (host runs); compose overrides them to `host.docker.internal` for containers. AWS endpoint overrides point at floci (`:4566`) so the prod plane can be exercised locally. Commit templates only — never a real `.env`.

## Provisioning (Orbit, never bare terraform)

Driven from `tools/orbit` against the shared config stack in `iac/config/terraform`. `--plane floci|aws` selects the target (default `floci`); component `users-secrets` (stack `users`, layer `secrets` in `orbit.yaml`).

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
go run ./cmd/orbit apply --plane floci users-secrets
go run ./cmd/orbit verify --plane floci users-secrets
```

There are no secrets make targets. The error hints in the prod config code name this Orbit command.

## See also

- [Configuration](../getting-started/configuration.md) · [Make Commands](../reference/make.md)
