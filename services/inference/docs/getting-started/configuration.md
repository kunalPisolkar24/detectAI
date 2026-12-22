# Configuration

All settings resolve once at boot into one typed `Settings` object (`app/config/settings.py`). A config change needs a restart. Most malformed values fall back to their default; credential, revision, provider, overlap, and log-level violations fail the boot.

## The two planes

`ENV_TYPE` is read from the process environment only, never from a file: exactly `prod` (trimmed, lowercased) selects prod, anything else selects dev. Any other non-`dev` value logs a warning and still boots dev.

| Plane | Source | Notes |
| --- | --- | --- |
| dev | process env, then a dotenv file (env vars win) | reflection on, local artifact cache, no AWS calls |
| prod | Secrets Manager blob `detectai/inference/secrets` + SSM parameters under `/detectai/inference/` | requires `AWS_REGION` in the process env; a key seeded on both AWS planes fails the boot |

Dev file plane, in detail (`app/config/adapters/dotenv.py`):

- Default path: `infra/environments/.env`, anchored at the service root (`parents[3]` of the adapter module), never your working directory. `make env` creates it from `infra/environments/.env.example`; Compose injects the same file as `env_file`.
- `DOTENV_PATH` in the process env overrides the path. A missing explicit path fails the boot; a missing default file is an empty plane (process env only).

`infra/environments/.env.example` is the dev template. It omits the `FLARE/SPARK_MODEL_REPO`, `*_REVISION`, and `*_DIR` keys, so the pinned defaults in `app/config/constants.py` apply; set them only to override a pin. Seeded-plane provisioning: [Secrets](../guides/secrets.md). Full resolution rules: [specification/references/config.md](../../specification/references/config.md).

## Knobs by group

### Plane selection

| Env key | Default | Meaning |
| --- | --- | --- |
| `ENV_TYPE` | — | `prod` → prod plane; anything else → dev |
| `DOTENV_PATH` | `infra/environments/.env` (service root) | dev file plane override; missing explicit path fails the boot |
| `AWS_REGION` | — | required by the prod plane, from the process env only |

### Transport and admission

| Env key | Default | Meaning |
| --- | --- | --- |
| `GRPC_PORT` | `50051` | bind port; unreadable or non-positive values fall back |
| `API_KEY` | — | required, at least 16 chars; `x-api-key` metadata must match |
| `HF_TOKEN` | unset | Hugging Face token for artifact pulls; public repos need none |
| `LOG_LEVEL` | `info` | base log level for every sink: `debug`, `info`, `warn`, `error`, `critical`; unknown values fail the boot, blank = `info` |
| `MAX_TEXT_CHARS` | `1000000` | over-limit text is rejected, never truncated |
| `MAX_INFLIGHT_REQUESTS` | `8` | server-wide concurrent RPC ceiling (`maximum_concurrent_rpcs`) |

### Chunking and verdicts

| Env key | Default | Meaning |
| --- | --- | --- |
| `CHUNK_TOKEN_LIMIT` | `512` | total tokens per chunk, special tokens included |
| `CHUNK_TOKEN_OVERLAP` | `0` | preceding context tokens carried per chunk; must leave ≥1 content token |
| `AI_DETECTION_THRESHOLD` | `0.5` | weighted mean at or above this reads as AI; out of `[0, 1]` falls back to 0.5 |

### Batching and concurrency

| Env key | Default | Meaning |
| --- | --- | --- |
| `FLARE_BATCH_SIZE` | `2` | widest call the flare engine accepts; unusable values fall back to `2` |
| `SPARK_BATCH_SIZE` | `4` | widest call the spark engine accepts; unusable values fall back to `4` |
| `MAX_CONCURRENT_BATCHES` | `2` | engine pool width **and** per-model admission permit |
| `ORT_INTRA_OP_THREADS` | `0` | `0` leaves ONNX Runtime's default |

### Models

| Env key | Default | Meaning |
| --- | --- | --- |
| `ENABLED_MODELS` | `spark` | `spark`, `flare`, or both; stored in canonical order (`flare`, `spark`) |
| `MODEL_CACHE_DIR` | `./models` | local artifact root; the Docker images set `/models` (Compose mounts `./models` there) |
| `FLARE_MODEL_REPO` | `kpisolkar24/detect-ai-flare` | Hugging Face repo id |
| `SPARK_MODEL_REPO` | `kpisolkar24/detect-ai-spark` | Hugging Face repo id |
| `FLARE_MODEL_REVISION` / `SPARK_MODEL_REVISION` | pinned SHAs in `app/config/constants.py` | full 40-char lowercase git SHAs, verified on disk |
| `FLARE_MODEL_DIR` / `SPARK_MODEL_DIR` | `onnx/fp32` / `onnx/fp16` | in-repo artifact directory |
| `FLARE_MAX_SEQUENCE_LENGTH` / `SPARK_MAX_SEQUENCE_LENGTH` | `512` | configured ceiling, cross-checked against the artifact's declared length |
| `INFERENCE_PROVIDERS` | `CPUExecutionProvider` | ordered ONNX Runtime providers; a requested provider missing from the session fails the boot |

Allowed provider names: `CPUExecutionProvider`, `CUDAExecutionProvider`, `TensorrtExecutionProvider`, `ROCMExecutionProvider`.

### Telemetry

| Env key | Default | Meaning |
| --- | --- | --- |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | unset | the gate: unset installs no telemetry at all |
| `NEW_RELIC_LICENSE_KEY` | unset | required when the endpoint is set, at least 16 chars |
| `OTEL_SERVICE_NAME` | `inference` | resource `service.name` |
| `OTEL_SERVICE_VERSION` | unset | resource `service.version`; `dev` when unset |
| `OTEL_TRACE_SAMPLE_RATIO` | `1.0` | must lie in `(0, 1]`, or the boot fails |

## Numeric bounds

| Bound | Default | Failure behavior |
| --- | --- | --- |
| API key length | 16 | boot fails on a short or missing key |
| Text length | 1,000,000 chars | `INVALID_ARGUMENT` |
| Chunk window | 512 total | clamped to the model ceiling (`min(CHUNK_TOKEN_LIMIT, ceiling)`); below 64 fails the boot |
| Overlap | 0 tokens | `overlap >= chunk limit` fails the boot; the window check leaves ≥1 content token |
| Batch width | 8 sequences | a wider engine call raises `EngineError` → `INTERNAL` |
| Threshold | `[0, 1]` | out-of-range falls back to 0.5 |
| Trace sample ratio | `(0, 1]` | boot fails outside the interval |
| Log level | `debug`/`info`/`warn`/`error`/`critical` | boot fails on an unknown value; blank = `info`; `warn` normalizes to `warning` |

## CPU and GPU

Default image: `cpu` (`onnxruntime`). `gpu` image swaps in `onnxruntime-gpu`; `infra/compose/compose.gpu.yml` sets `INFERENCE_PROVIDERS=CUDAExecutionProvider,CPUExecutionProvider` and reserves the NVIDIA device. Because the loader verifies every requested provider is effective, a missing CUDA device fails the boot instead of silently falling back to CPU. See [Models and artifacts](../concepts/models.md).

## Next

- **[Quick Start](quickstart.md)** — boot with these values.
- **[Testing](../guides/testing.md)** — run the suites.
- **[Make targets](../reference/make.md)** — the commands.
