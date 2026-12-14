# Secrets

This service keeps secrets deliberately small: **one credential guards every webhook** — `PADDLE_WEBHOOK_SECRET`, the value Paddle signs with — plus the observability license key when telemetry is on. This page covers where each value lives per plane, how the runtime handles it, and how it is provisioned and rotated.

## Where each value lives

| Value | Dev plane | Prod plane | Load/e2e rig |
|-------|-----------|------------|--------------|
| `PADDLE_WEBHOOK_SECRET` | process env, or `infra/environments/.env` (env wins) | Secrets Manager blob (`detectai/payment-webhook/secrets`) | `infra/environments/.env.load` (must match the service's value) |
| `NEW_RELIC_LICENSE_KEY` | process env, or `infra/environments/.env` | Secrets Manager blob — same JSON object | not needed |

Files that hold real values (`infra/environments/.env`, `infra/environments/.env.load`) are gitignored; only their committed templates (`.env.example`, `.env.load.example`) ever enter the repository.

## How the secret resolves at boot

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

Two things the resolution guarantees:

- **The boot validates the credential itself** — not just presence, but the 16-character floor. No request ever runs against a service whose credential was never checked.
- **The value is read once** and frozen for the process lifetime. Rotating the secret therefore needs a restart to take effect — see [rotation](#rotation) below.

## How the secret is checked at runtime

Every delivery carries Paddle's signature header; the verifier recomputes the HMAC and compares constant-time:

| Rule | Why |
|------|-----|
| `Paddle-Signature` is the only carrier | one credential, one comparison path to test |
| constant-time compare (`hmac.Equal`) | timing cannot be used to extract the secret byte by byte |
| missing vs stale vs tampered are indistinguishable in the response | the caller learns nothing by trying variants |
| rejections log at warning level without the attempted header or signature | an incident shows *what happened*, never *what the attacker typed* |
| probes stay open | monitoring does not need (or hold) the secret |

## Provisioning the prod secret

The seed lives in `infra/environments/.env` (copied from `.env.example`) and provisioning is driven by Orbit from `tools/orbit` — the `payment-webhook-secrets` component in repo-root `orbit.yaml` seeds the Secrets Manager blob and the SSM tree from it, via the shared config stack in `iac/config/terraform`:

```sh
cd tools/orbit
go run ./cmd/orbit check --plane floci        # validate the values files, preview the plane — no terraform
go run ./cmd/orbit plan --plane floci payment-webhook-secrets
go run ./cmd/orbit apply --plane floci payment-webhook-secrets   # apply + verify (auto on floci; --yes on real AWS)
go run ./cmd/orbit verify --plane floci payment-webhook-secrets  # match the live plane (fingerprints only)
```

Every verb takes `--plane floci|aws` (default floci). The payload seeded by that flow is a JSON object whose keys are the env names — `PADDLE_WEBHOOK_SECRET` and `NEW_RELIC_LICENSE_KEY` are simply entries in it. The prod plane resolves the *whole* blob at once at boot and treats secrets and SSM parameters as disjoint planes: a key seeded into both is an operator error the boot refuses to paper over. The full annotation is the [config spec](../../specification/references/config.md).

### Rotation

1. Update the value in the plane it lives in (`go run ./cmd/orbit apply --plane floci payment-webhook-secrets` from `tools/orbit` for prod; edit the file for dev).
2. Restart the service. Config is resolved **once** per boot, so a rotated key goes live exactly when a new instance starts — and never mid-flight.

For a real rotation, Paddle's dashboard and this secret must change together: the dashboard pairs its destination with one signing secret at a time.

## Hygiene checklist

- [ ] Real values only in gitignored files — never in templates, no matter how harmless they look
- [ ] `PADDLE_WEBHOOK_SECRET` is ≥ 16 characters (the boot enforces it; make it long anyway)
- [ ] Nothing echoes the credential into logs — the application layer already never does; keep your own tooling equally quiet
- [ ] Do not add a second webhook credential ("the same key in an `x-api-key` header too") — the internal-face credential retired with the rebuild; one secret, one header
- [ ] Rotate with *only* the documented apply + restart flow, so every component reads the same version

## Next Steps

- **[Configuration](../getting-started/configuration.md)** — the credential's validation table and plane rules
- **[Quick Start](../getting-started/quickstart.md)** — setting a local secret in the first-run flow
