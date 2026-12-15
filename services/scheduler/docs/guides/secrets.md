# Secrets

Two credentials: `USERS_API_KEY` (every job call) and `NEW_RELIC_LICENSE_KEY` (only when OTLP is on). Real values live only in gitignored `infra/environments/.env`; the committed file is the `.example` template.

## Where each value lives

| Value | Dev | Prod |
|-------|-----|------|
| `USERS_API_KEY` | process env, else `infra/environments/.env` | Secrets Manager blob `detectai/scheduler/secrets` |
| `NEW_RELIC_LICENSE_KEY` | process env, else `infra/environments/.env` | same blob |

`USERS_API_KEY` must have the same value as the users service `API_KEY`. A length under 16 chars fails the boot in every plane.

## Boot resolution

```mermaid
graph TB
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev"| DEV["process environment wins<br/>over infra/environments/.env<br/>(missing file = empty plane)"]
    FLICK -->|"prod"| FETCH["secrets blob first,<br/>then the SSM tree"]
    FETCH --> OVERLAP{"key on both planes<br/>(case-insensitive)?"}
    OVERLAP -->|"yes"| DIE["boot fails:<br/>names the colliding keys<br/>+ the Orbit re-apply command"]
    OVERLAP -->|"no"| CHECK
    DEV --> CHECK{"credentials present<br/>and ≥ 16 chars?"}
    DIE --> END(["end"])
    CHECK -->|"no"| FAIL["boot fails:<br/>named config error,<br/>the value never echoed"]
    CHECK -->|"yes"| LOCKED["frozen for the process<br/>rotation takes a restart"]
    LOCKED --> END
    FAIL --> END
```

Read once, frozen for the process lifetime. Rotation = update the plane + restart.

## Outbound checking

| Rule | Why |
|------|-----|
| `x-api-key` is the only outbound carrier | one credential, one comparison path on the users side |
| Probes take no credential | monitoring needs no secret |
| Failures never echo the attempted value | a wrong key in config must not leak into logs |

Never log a secret value or the `USERS_API_KEY`. Do not add a second carrier (`Authorization: Bearer`).

## Provisioning (Orbit)

The `scheduler-secrets` component (`orbit.yaml`) seeds the Secrets Manager blob + SSM tree from `services/scheduler/infra/environments/.env`, via `iac/config/terraform`. Drive it through Orbit only — never bare `terraform` against `iac/config`:

```sh
cd tools/orbit
go run ./cmd/orbit check --plane floci                            # validate values files, no terraform
go run ./cmd/orbit plan --plane floci scheduler-secrets
go run ./cmd/orbit apply --plane floci scheduler-secrets          # apply + verify (--yes on real AWS)
go run ./cmd/orbit verify --plane floci scheduler-secrets         # live plane vs files (fingerprints only)
```

`--plane floci|aws` (default floci). Seeded keys (env-named):

| Plane | Keys |
|-------|------|
| Secrets blob `detectai/scheduler/secrets` | `USERS_API_KEY`, `NEW_RELIC_LICENSE_KEY` |
| SSM tree `/detectai/scheduler/` | `PORT`, `DRAIN_TIMEOUT`, `USERS_BASE_URL`, `JOB_TIMEOUT`, `PAYMENT_BATCH_TIMEOUT`, `SESSION_CLEANUP_BATCH_LIMIT`, `PAYMENT_SWEEP_BATCH_LIMIT`, `PAYMENT_EVENTS_CLEANUP_BATCH_LIMIT`, `PAYMENT_EVENTS_OLDER_THAN`, `PAYMENT_BATCH_LIMIT`, `PAYMENT_BATCH_LEASE`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`, `OTEL_TRACE_SAMPLE_RATIO` |

The two planes are disjoint; a key in both fails the boot (see [Configuration](../getting-started/configuration.md)). `PADDLE_ENVIRONMENT` and the four `*_SPEC` keys are **not** seeded — prod keeps the `sandbox` default and registers no cron jobs unless they are added to the SSM tree. Optional `SECRET_RECOVERY_WINDOW` in the values file sets the AWS secret recovery window (Orbit-level, not service config).

## Rotation

1. Update the value: Orbit `apply` for prod, edit `infra/environments/.env` for dev.
2. Restart the service (config is boot-frozen).
3. Rotate both sides together: `USERS_API_KEY` here must change with the users service `API_KEY` in the same step.

## Hygiene

- [ ] Real values only in gitignored `infra/environments/.env`, never templates
- [ ] Secret ≥ 16 chars (boot enforces; use a long random value anyway)
- [ ] No credential in logs (app never logs it; keep tooling quiet too)
- [ ] One carrier only — no second outbound credential header

## Next

- **[Configuration](../getting-started/configuration.md)** — validation table and plane rules
- **[Quick Start](../getting-started/quickstart.md)** — local secret in the first-run flow
