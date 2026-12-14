# Secrets

Inference reads secrets from the seeded config planes, not from files in the image. The `inference-secrets` component in repo-root `orbit.yaml` is the declaration; Orbit provisions the values; the running process resolves them through AWS adapters.

## The declaration

The `inference-secrets` component names three secrets and a set of SSM parameters:

| Piece | Keys | Notes |
| --- | --- | --- |
| Secrets Manager | `API_KEY`, `HF_TOKEN`, `NEW_RELIC_LICENSE_KEY` | `API_KEY` and the New Relic key have a 16-char floor |
| SSM | `GRPC_PORT` … `OTEL_TRACE_SAMPLE_RATIO` | non-secret knobs, one parameter per env key |

`API_KEY` must be at least 16 characters or boot fails. `NEW_RELIC_LICENSE_KEY` is required only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set — an unset endpoint is a legitimate telemetry-free boot.

## The planes

| Plane | Source | Selection |
| --- | --- | --- |
| dev | `infra/environments/.env` plus the process env | any `ENV_TYPE` other than `prod` |
| prod | Secrets Manager + SSM under `/detectai/inference/` | `ENV_TYPE=prod`, requires `AWS_REGION` |

A key seeded on both planes is rejected at boot; the same name must not carry two values. Dev values live in `infra/environments/.env` (gitignored); `infra/environments/.env.example` is the template.

## Provisioning with Orbit

All verbs go through Orbit from `tools/orbit`, against the shared config stack in `iac/config/terraform`.

```sh
cd tools/orbit
go run ./cmd/orbit check --plane floci          # validate the values files and preview the plane (no terraform)
go run ./cmd/orbit plan --plane floci inference-secrets
go run ./cmd/orbit apply --plane floci inference-secrets   # apply + verify; --yes required on AWS
go run ./cmd/orbit verify --plane floci inference-secrets  # compare fingerprints
```

`apply` verifies the seeded keys as part of the run. The seeder assumes a carrier role and prompts for MFA when needed; `go run ./cmd/orbit session clear --plane <plane> inference-secrets` drops the cached session.

Never commit `.env`, `.env.*`, or credentials. The only declaration in git is the `inference-secrets` component in `orbit.yaml`.

## What boot does with them

`ConfigFactory` selects a provider by plane. Dev reads dotenv with environment variables winning; prod fetches the secret and the parameters, then `Settings.from_provider` validates everything into one typed object. See [specification/references/config.md](../../specification/references/config.md).

## Next

- **[Configuration](../getting-started/configuration.md)** — the resulting knobs.
- **[Testing](testing.md)** — how the prod plane is exercised locally.
