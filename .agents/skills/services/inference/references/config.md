# Config: planes, Settings, and boot gates

Use this file for config changes and boot refusals. Config resolves once at boot. A running process never re-reads config.

## The flick

- Read `ENV_TYPE` from the process environment only. `deployment_flick` returns prod only for the exact value `prod` after trimming whitespace and lowering case. Every other value returns dev.
- Never read the flick from the dotenv file or from AWS. A file value must not flip the plane selection.
- `ConfigFactory.create` logs a warning and boots dev for a raw value that is neither `dev` nor `prod`.
## Dev plane

- Merge in this order: dotenv file values first, process environment second. The process environment wins per key.
- The default dotenv path is package-anchored: `Path(__file__).parents[3] / "infra" / ".env"` in `app/config/adapters/dotenv.py`. The code default reads `infra/.env`. The file `make env` creates at `infra/environments/.env` is not the file the default dev plane reads.
- `DOTENV_PATH` in the process environment overrides the default path. A constructor path argument overrides `DOTENV_PATH`.
- A missing explicit dotenv path fails the boot with `DotEnvError`. The message names the path and the remedy.
- A missing default dotenv path is an empty plane. The adapter logs the absence at info level and boot continues on process environment values.
- The adapter parses once at construction. `fetch()` returns a copy of the parsed dict. Parsing writes nothing to `os.environ`. Entries with no value are dropped.

## Prod plane

- Fetch the Secrets Manager blob first. Fetch the SSM parameter prefix second. A secrets failure lands before the SSM client exists.
- Treat the planes as disjoint. Compute the case-insensitive key overlap of the two fetches. Raise `ConfigError` on any overlap. Name the overlapping keys in the message.
- Merge blob values and SSM values into one dict after the overlap check.
- Fetch each plane once, at adapter construction. A key seeded after boot stays invisible until restart. `fetch()` returns a copy of the cached dict.
- Read `AWS_REGION` from the process environment. A missing region fails the boot with `ConfigFetchError` before any client exists. Credentials ride the boto3 default chain.
- Plane coordinates live in `app/config/adapters/constants.py`: SSM prefix, secret name, and `DOTENV_PATH`. Read the literals there.
## SSM and secrets adapter rules

- Read SSM with the paginator for `get_parameters_by_path`, recursive, decryption off. Strip the prefix from each parameter name to form the key. Skip an empty key.
- Reject any `SecureString` entry. Secrets belong in the blob. Plain entries only.
- Read the secrets blob as one JSON object of env-named keys. A missing `SecretString`, a non-JSON blob, or a non-object JSON value fails the fetch with the remedy in the message.
- Coerce blob keys and values with `str()` at fetch time. Import `boto3` inside `create_client`. Import `botocore` exceptions inside each fetch method. A dev boot pays no AWS import cost.

## Settings consumption

`Settings.from_provider` reads `provider.get(field.upper())` for each model field and validates the collected dict through `model_validate`. A seeded key with no matching field is ignored. String plane values enter through validation, where the before-validators own coercion.

## Boot-stop failures

- `api_key` missing or shorter than 16 characters. The empty default plus `min_length=16` gives one failure path for missing and short values.
- A model revision that is not a full 40-character lowercase hex SHA. `GIT_SHA_PATTERN` in `app/config/constants.py` is the gate.
- `enabled_models` empty, or naming a key outside `MODEL_KEYS`. The validator deduplicates, then returns names in canonical order.
- `inference_providers` empty, or naming a provider outside the allowed set in `app/config/constants.py`.
- `chunk_token_overlap` greater than or equal to `chunk_token_limit`. The model validator fails the boot before any pull.
- `OTEL_EXPORTER_OTLP_ENDPOINT` set with `NEW_RELIC_LICENSE_KEY` missing or shorter than 16 characters. A blank endpoint normalizes to unset and counts as unset.
- `otel_trace_sample_ratio` outside `(0, 1]`.

## Fail-closed-to-default behavior

- An unreadable, non-positive, boolean, or unparseable positive-int value falls back to the field default. Knobs: gRPC port, max text chars, chunk token limit, batch size, per-model sequence lengths, concurrency knobs. The fallback helpers live at the top of `app/config/settings.py`.
- `chunk_token_overlap` falls back to 0 on a negative, boolean, or unparseable value.
- `ort_intra_op_threads` falls back to 0 on an unusable value. Zero leaves the ONNX Runtime default in force.
- `ai_detection_threshold` falls back to its default outside `[0, 1]`, on a boolean, and on an unparseable value.
- A per-model batch override that is unusable falls back to no override. The global batch knob then governs.
- `log_level` falls back to `INFO` outside the allowed level set in `app/config/constants.py`. Valid values normalize by strip and upper-case.
- A blank `hf_token` normalizes to unset. A public-repo pull needs no token passage.
- Only the boot-stop list stops the boot for a bad value. Every other knob degrades to the listed default.

Defaults, single-sourced in `app/config/constants.py` and `app/config/settings.py`:

| Knob | Default |
|---|---|
| gRPC port | 50051 |
| `MAX_TEXT_CHARS` | 1000000 |
| `CHUNK_TOKEN_LIMIT` | 512 |
| `CHUNK_TOKEN_OVERLAP` | 0 |
| `INFERENCE_BATCH_SIZE` | 8 |
| `MAX_CONCURRENT_BATCHES` | 2 |
| `MAX_INFLIGHT_REQUESTS` | 8 |
| Per-model sequence ceiling | 512 |
| `AI_DETECTION_THRESHOLD` | 0.5 |
| `ENABLED_MODELS` | `spark` only |
| `INFERENCE_PROVIDERS` | `CPUExecutionProvider` only |
| `ORT_INTRA_OP_THREADS` | 0 |
| Trace sample ratio | 1.0 |

Model repos, pinned revisions, and artifact directories live in `app/config/constants.py` and the per-model `Settings` fields. Read the literals there. Apply the 40-hex revision gate to any change.
## Secrets stack operations

- Edit `infra/environments/.env` first. The file is the single input to the stack. Drive seeding through Orbit, via the `iac` skill: `check`, `plan`, `apply`, `verify`. Error strings in this service that name a make target for applying planes are stale. The Orbit verbs are the path.
- Restart the service after any seeding change. The prod plane fetches once at boot.

The seeding mechanism itself belongs to the `iac` skill. This file owns the inference keys, floors, and boot semantics.

[Back to the briefing](../SKILL.md)
