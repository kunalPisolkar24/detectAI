# Secrets

Two credentials: `PADDLE_WEBHOOK_SECRET` (every delivery) and `NEW_RELIC_LICENSE_KEY` (only when OTLP is on). Real values live only in gitignored `infra/environments/.env` / `.env.load`; committed files are the `.example` templates.

## Where each value lives

| Value | Dev | Prod | Load/e2e rig |
|-------|-----|------|--------------|
| `PADDLE_WEBHOOK_SECRET` | process env, else `infra/environments/.env` | Secrets Manager blob `detectai/payment-webhook/secrets` | `infra/environments/.env.load` (must equal the service's) |
| `NEW_RELIC_LICENSE_KEY` | process env, else `infra/environments/.env` | same blob | not needed |

## Boot resolution

```mermaid
graph LR
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev"| DEV["process environment<br/>wins over infra/environments/.env"]
    FLICK -->|"prod"| PROD["one Secrets Manager fetch:<br/>the JSON blob of env-named keys"]
    DEV --> CHECK{"secret present<br/>and ≥ 16 chars?"}
    PROD --> CHECK
    CHECK -->|"no"| DIE["boot fails:<br/>named config error,<br/>the value never echoed"] --> END(["end"])
    CHECK -->|"yes"| LOCKED["frozen for the process<br/>rotation takes a restart"]
    LOCKED --> END
```

Read once, frozen for the process lifetime. Rotation = update the plane + restart.

## Runtime checking

| Rule | Why |
|------|-----|
| `Paddle-Signature` is the only carrier | one credential, one comparison path |
| Constant-time `hmac.Equal` | no timing oracle on the secret |
| Missing/stale/tampered indistinguishable (401 generic) | caller learns nothing by trying variants |
| Rejections log at Warn without header/signature/body | incidents show what happened, never what was sent |
| Probes stay open | monitoring needs no secret |

Never log a secret, signature value, or request body. Do not add a second carrier (`x-api-key`, `Authorization`).

## Provisioning (Orbit)

The `payment-webhook-secrets` component (`orbit.yaml`) seeds the Secrets Manager blob + SSM tree from `services/payment-webhook/infra/environments/.env`, via `iac/config/terraform`. Drive it through Orbit only — never bare `terraform` against `iac/config`:

```sh
cd tools/orbit
go run ./cmd/orbit check --plane floci                                # validate values files, no terraform
go run ./cmd/orbit plan --plane floci payment-webhook-secrets
go run ./cmd/orbit apply --plane floci payment-webhook-secrets        # apply + verify (--yes on real AWS)
go run ./cmd/orbit verify --plane floci payment-webhook-secrets       # live plane vs files (fingerprints only)
```

`--plane floci|aws` (default floci). Seeded blob keys (env-named): `PADDLE_WEBHOOK_SECRET`, `NEW_RELIC_LICENSE_KEY`. SSM keys: `PORT`, `DRAIN_TIMEOUT`, `MAX_BODY_BYTES`, `QUEUE_URL`, `PUBLISH_BUDGET`, `OTEL_*` — the two planes are disjoint; a key in both fails boot (see [Configuration](../getting-started/configuration.md)). Optional `SECRET_RECOVERY_WINDOW` in the values file sets the AWS secret recovery window (Orbit-level, not service config). Full annotation: [config spec](../../specification/references/config.md).

## Rotation

1. Update the value: Orbit `apply` for prod, edit `infra/environments/.env` for dev.
2. Restart the service (config is boot-frozen).
3. For the webhook secret, change Paddle's dashboard signing secret at the same time — one destination pairs with one secret.

## Hygiene

- [ ] Real values only in gitignored files, never templates
- [ ] Secret ≥ 16 chars (boot enforces; use a long random value anyway)
- [ ] No credential in logs (app never logs it; keep tooling quiet too)
- [ ] One carrier only — no second webhook credential header

## Next

- **[Configuration](../getting-started/configuration.md)** — validation table and plane rules
- **[Quick Start](../getting-started/quickstart.md)** — local secret in the first-run flow
