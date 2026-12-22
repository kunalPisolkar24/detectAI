# Config: flick, planes, Resolve contract, and users-match rules

Use this file for config changes and refused-boot diagnosis. Config resolves once at boot. A running process never re-reads a plane; a Lambda container re-reads only at cold start.

## The flick

- Read `ENV_TYPE` from the process environment only. Unset or empty returns `dev`. Only the exact values `dev` and `prod` serve. Any other value fails the boot.
- Apply no trimming and no case-folding to the flick, and read no flick value from a dotenv file or from AWS. `DEV` and `prod ` fail; the process environment alone selects the plane.

## Dev plane

- Merge in this order: dotenv file values first, process environment second. The process environment wins per key, including an exported empty value.
- Read the default dotenv file from `infra/environments/.env` relative to the working directory. A missing default file is an empty plane; boot continues on environment values alone. `make run` sources the same file into the shell, and compose injects it through `env_file`; both mask the default path.

## Dotenv grammar

- Trim each line. Skip blank lines and lines starting with `#`.
- Split on the first `=`. Trim the key and the value.
- Drop blank keys and blank values. The last assignment wins. Strip no quotes, handle no `export` prefix, and strip no inline comment; the value is the raw text after the first `=`, trimmed.
- Fail the boot on a line without `=`, naming the line number.

## Prod plane

- Fetch the Secrets Manager blob first. Fetch the SSM parameter tree second. Each fetch runs once, at construction.
- Treat the planes as disjoint. Compare keys case-insensitively across the two fetches. Fail the boot on any overlap and name the colliding keys.
- Merge blob and tree values by original-case key after the overlap check. Read no process environment value into the prod plane except `ENV_TYPE` selection and AWS bootstrap resolution.
- Read the secrets blob under `detectai/workers/secrets` as one JSON object of string values. A missing `SecretString`, non-JSON content, a non-object value, or a non-string entry fails the fetch.
- Read SSM under prefix `/detectai/workers/`, recursive, with decryption off, following pagination to the end. Strip the prefix from each parameter name. Reject any `SecureString` entry; secrets belong in the blob.

## Bootstrap variables

- Resolve AWS region, credentials, and endpoint overrides through the SDK default chain; plane code reads none of them directly. Require a resolved region for a prod boot: an empty region fails with `AWS_REGION` named in the message.
- Apply `AWS_ENDPOINT_URL_SQS` from the plane as the poller client's explicit base endpoint. Secrets Manager and SSM endpoint overrides stay ambient SDK bootstrap data.

## Resolve defaults

Defaults live in `internal/config/constants.go`. `Resolve` starts from them and overrides per key.

| Knob | Default |
|---|---|
| `PORT` | 8096 |
| `DRAIN_TIMEOUT` | 5s |
| `POLL_WAIT` | 20s |
| `POLL_BATCH_SIZE` | 10 |
| `INGEST_TIMEOUT` | 30s |
| `PADDLE_ENVIRONMENT` | `sandbox` |
| `OTEL_SERVICE_NAME` | `workers` |
| `OTEL_SERVICE_VERSION` | `dev` |
| `OTEL_TRACE_SAMPLE_RATIO` | 1.0 |

## Fail-fast rules

`Resolve` checks fields in this order: `PORT`, `DRAIN_TIMEOUT`, `POLL_WAIT`, `INGEST_TIMEOUT`, `USERS_BASE_URL`, `USERS_API_KEY`, `PADDLE_ENVIRONMENT`, `PAYMENTS_QUEUE_URL`, `AWS_ENDPOINT_URL_SQS`, observability keys. Boot errors report the first failing field in that order. Stop the boot on:

- A present `PORT` that is blank, non-numeric, or outside 1–65535.
- A present `DRAIN_TIMEOUT`, `POLL_WAIT`, or `INGEST_TIMEOUT` that is unparsable or not positive. No duration falls back to its default in this service.
- `POLL_WAIT` above 20s, the SQS long-poll ceiling.
- `USERS_BASE_URL` missing or not an `http(s)` URL with a host.
- `USERS_API_KEY` missing, blank after trim, or under 16 characters after trim. Trim the credential before the length check and before use; never echo the attempted value in an error.
- `PADDLE_ENVIRONMENT` present, non-blank, and neither `sandbox` nor `production`.
- `PAYMENTS_QUEUE_URL` missing or not an `http(s)` URL with a host. Boot checks no queue existence and no queue type.
- `AWS_ENDPOINT_URL_SQS` present, non-blank, and malformed.
- `OTEL_EXPORTER_OTLP_ENDPOINT` set with `NEW_RELIC_LICENSE_KEY` under 16 characters.
- `OTEL_TRACE_SAMPLE_RATIO` present and outside `(0, 1]`, including unparsable, `NaN`, and infinities.

## Fail-closed-to-default rules

Fall back to the default, with no boot error, for `POLL_BATCH_SIZE` when the value is blank, unparsable, zero, negative, or above 10. Blank `PADDLE_ENVIRONMENT`, `OTEL_SERVICE_NAME`, and `OTEL_SERVICE_VERSION` also keep their defaults. Ignore plane keys with no `Config` field. Unknown keys never fail `Resolve`. `PAYMENTS_QUEUE_ARN` alone is optional at resolve time and trimmed when present: absent or blank, the registry drops the route and Lambda mode fails every batch as unregistered, so seed it in every plane that serves Lambda.

## Users-match rules

- Seed `USERS_API_KEY` with the same value as the users service `API_KEY`. This service sends it as `x-api-key` on every ingest call and cannot verify the equality itself; a mismatch surfaces as users-side auth failures and redeliveries, never as a boot refusal here.
- Seed `PADDLE_ENVIRONMENT` to match the users service environment for the deployment. Every ingest request carries it as `environment`. Boot validates only that the value is `sandbox` or `production`.

## Error rules

- Wrap every config failure once in `*config.ConfigError` at `Load`. The process exits on that error; in Lambda mode the same failure becomes a per-invocation error from `failedHandler`. Never echo a credential value in an error; echo the offending raw value for `PORT`, durations, URLs, environment, and sample ratio.

## Provisioning

- Seed the prod planes through Orbit against the config stack. The `orbit` skill owns the driver and verbs; the `iac-config` skill owns key placement. This service enforces disjointness only. Plane error strings name the Orbit apply command (`workers-secrets`); no `make secrets-*` target exists in this tree.
- Restart after any seeding change. Each plane fetch runs once at boot.

[Back to the briefing](../SKILL.md)
