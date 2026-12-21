# Config: planes, Settings, and the secrets stack

Use this file for config changes and for the AWS secrets stack. Config resolves once at boot. A running process never re-reads config.

## The flick

- Read `ENV_TYPE` from the process environment only. `deployment_flick` in `config/settings.py` returns `PROD` only for the exact value `prod`, after trimming whitespace and lowering case. Every other value returns `DEV`.
- Never read the flick from the dotenv file or from AWS. A file or plane value must not flip the plane selection.
- `ConfigFactory.create` logs a warning and boots dev when the value is neither `dev` nor `prod`.

## Dev plane

- Merge in this order: dotenv file values first, process environment second. The process environment wins per key.
- A missing default dotenv plane is an empty plane. Log the absence at info level and continue on environment values alone.
- A missing explicit dotenv path fails the boot. The explicit path comes from the `DOTENV_PATH` variable or not at all. State the path and the remedy in the `DotEnvError` message.
- Anchor the default dotenv path to the package tree, never to the working directory. Uvicorn, pytest, and compose must resolve the same plane from different working directories.

## Prod plane

- Fetch the Secrets Manager blob first. Fetch the SSM parameter prefix second. A secrets failure lands before the SSM client exists.
- Treat the planes as disjoint. Compute the case-insensitive key overlap of the two fetches. Raise `ConfigError` on any overlap. Name the overlapping keys in the message.
- Merge blob values and SSM values into one dict after the overlap check.
- Fetch each plane once, at construction. A key seeded after boot stays invisible until restart.
- Read the secrets blob as one JSON object of env-named keys. A missing `SecretString`, a non-JSON blob, or a non-object JSON value fails the fetch with the remedy in the message.
- Read SSM with the paginator for `get_parameters_by_path` under prefix `/detectai/document-parser/`, recursive, decryption off. Reject any `SecureString` entry. Secrets belong in the blob. Plain `String` entries only.
- Build AWS clients per plane selection in `AWSClientFactory`. Require `AWS_REGION` in the environment for a prod boot. Credentials ride the boto3 default chain.

## Settings rules

`Settings.from_provider` reads `provider.get(field.upper())` for each model field and validates the collected dict through `model_validate`. A seeded key with no matching field is ignored.

Boot-stop failures:

- `api_key` missing or shorter than 16 characters. The empty default plus `min_length=16` gives one failure path for missing and short values.
- `OTEL_EXPORTER_OTLP_ENDPOINT` set with `NEW_RELIC_LICENSE_KEY` missing or shorter than 16 characters. A blank endpoint normalizes to `None` and counts as unset.
- A cleaning ratio outside the strict range in `settings.py`, or `repetition_min_pages` below 2. A deletion rule never loosens silently.
- `otel_trace_sample_ratio` outside `(0, 1]`.
- `LOG_LEVEL` naming anything other than `debug`, `info`, `warn`, `error`, or `critical` (blank counts as `info`; `warn` normalizes to `warning`).

Fail-closed-to-default behaviour:

- An unreadable, non-positive, boolean, or unparseable bound value falls back to the field default. Bounds: upload limit, PDF pages, DOCX uncompressed bytes, output characters, processing budget. A non-finite budget falls back to the default.
- Only the credential stops the boot for a missing value. Every bound degrades to the safe default instead.

Defaults, single-sourced in `constants.py` files and consumed by `Settings`:

| Knob | Default |
|---|---|
| `UPLOAD_LIMIT_BYTES` | 3 MiB (3145728) |
| `MAX_PDF_PAGES` | 1000 |
| `DOCX_MAX_UNCOMPRESSED_BYTES` | 30 MiB (31457280) |
| `PROCESSING_BUDGET_SECONDS` | 10.0 |
| `OUTPUT_CHAR_LIMIT` | 1000000 |
| `API_KEY_MIN_LENGTH` | 16 |
| `NEW_RELIC_LICENSE_KEY_MIN_LENGTH` | 16 |
| `OTEL_SERVICE_NAME` | `document-parser` |
| `LOG_LEVEL` | `info` |

## Secrets stack operations

- Edit `infra/environments/.env` first. The file is the single input to the stack.
- Run Orbit verbs (per the `orbit` skill) in this order: `check`, `plan`, `apply`, `verify`. `apply` verifies the seeded plane as part of the run. `verify` compares the live plane with the env file by fingerprint and exits 1 on drift.
- Never run a bare `terraform init` in `iac/config/terraform`. Orbit composes the backend per plane.
- Expect the state bucket and the seeder role to be created on demand. Real-AWS verbs assume the seeder role with MFA. The session caches under `~/.local/share/orbit/detectai/sessions/`. One plan-to-apply stretch prompts once.
- `--plane floci` targets the emulator. `--plane aws` targets real AWS and requires `--yes` on apply. The emulator uses a zero-day secret recovery window. Real AWS uses the window seeded in the stack declaration.
- Destroy without `--purge-state` removes the blob and the SSM parameters and keeps the bucket, the ledger, and the role. Add `--purge-state` to remove state and the bucket. Add `--drop-seeder` to remove the role.
- Restart the service after any seeding change. The prod plane fetches once at boot.

The seeding mechanism itself belongs to the `iac-config` skill. This file owns the document-parser keys, floors, and boot semantics.

[Back to the briefing](../SKILL.md)
