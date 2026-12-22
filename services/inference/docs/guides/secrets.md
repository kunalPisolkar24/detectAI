# Secrets

Prod never reads secrets from files in the image. The `inference-secrets` component in repo-root `orbit.yaml` declares what is seeded; Orbit (the external stack driver) provisions it; the running process resolves it through boto3 adapters at boot. SSM here is AWS Systems Manager Parameter Store.

## The declaration

| Piece | Keys | Notes |
| --- | --- | --- |
| Secrets Manager blob `detectai/inference/secrets` | `API_KEY` (required), `HF_TOKEN`, `NEW_RELIC_LICENSE_KEY` (optional) | `API_KEY` and the New Relic key have a 16-char floor |
| SSM parameters under `/detectai/inference/` | `GRPC_PORT`, `LOG_LEVEL`, `MAX_TEXT_CHARS`, `CHUNK_TOKEN_LIMIT`, `CHUNK_TOKEN_OVERLAP`, `MAX_CONCURRENT_BATCHES`, `MAX_INFLIGHT_REQUESTS`, `FLARE_BATCH_SIZE`, `SPARK_BATCH_SIZE`, `FLARE_MAX_SEQUENCE_LENGTH`, `SPARK_MAX_SEQUENCE_LENGTH`, `AI_DETECTION_THRESHOLD`, `INFERENCE_PROVIDERS`, `ORT_INTRA_OP_THREADS`, `MODEL_CACHE_DIR`, `ENABLED_MODELS`, `FLARE/SPARK_MODEL_REPO`, `FLARE/SPARK_MODEL_REVISION`, `FLARE/SPARK_MODEL_DIR`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`, `OTEL_TRACE_SAMPLE_RATIO` | non-secret knobs, one plain-`String` parameter per env key; the four `OTEL_*` keys and the `FLARE/SPARK_MODEL_*` pin keys are optional (an unseeded pin falls back to the `app/config/constants.py` default) |

`AWS_REGION` is not seeded — the prod plane reads it from the process environment, and its absence fails the boot.

## The planes

| Plane | Source | Selection |
| --- | --- | --- |
| dev | process env over a dotenv file (default `infra/environments/.env`; `DOTENV_PATH` overrides) | any `ENV_TYPE` other than `prod` |
| prod | Secrets Manager + SSM under `/detectai/inference/` | `ENV_TYPE=prod`, requires `AWS_REGION` |

The two prod planes must be disjoint: the same key in both the blob and the parameter tree fails the boot. Values are fetched once at construction; a key seeded after boot stays invisible until restart. Dev values normally live in `infra/environments/.env` (gitignored; Compose injects it as `env_file`) — see [Configuration](../getting-started/configuration.md) for how the dev file plane actually resolves.

At least 16 characters is required for `API_KEY` always, and for `NEW_RELIC_LICENSE_KEY` only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set. An unset endpoint is a legitimate telemetry-free boot.

## Provisioning with Orbit

All verbs go through the `orbit` binary from the repo root, against the shared config stack in `iac/config/terraform`:

```sh
orbit check --plane floci          # validate values and preview the plane (takes no target, runs no terraform)
orbit plan --plane floci inference-secrets
orbit apply --plane floci inference-secrets   # apply + verify; --yes required on the aws plane
orbit verify --plane floci inference-secrets  # compare fingerprints
orbit session clear --plane floci inference-secrets  # drop the cached carrier session
```

`apply` verifies the seeded keys as part of the run. The seeder assumes a carrier role and prompts for MFA when needed. Never run a bare `terraform init/apply` against `iac/config/terraform` for this — Orbit owns that stack. Never commit `.env` files or credentials; the only declaration in git is the `inference-secrets` component in `orbit.yaml`.

## What boot does with them

`ConfigFactory.create()` selects the provider by plane. Dev merges dotenv under the process env. Prod fetches the secret blob first, then the SSM parameters, rejects overlaps, and merges both. `Settings.from_provider()` then validates everything into one typed object. See [specification/references/config.md](../../specification/references/config.md).

## Next

- **[Configuration](../getting-started/configuration.md)** — the resulting knobs.
- **[Testing](testing.md)** — how the prod plane is exercised locally (floci emulator).
