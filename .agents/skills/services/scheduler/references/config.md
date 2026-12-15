# Config: flick, planes, Resolve contract, and environment-match rules

Use this file for config changes and refused-boot diagnosis. Config resolves once at boot. A running process never re-reads a plane.

## The flick

- Read `ENV_TYPE` from the process environment only. Unset or empty returns `dev`. Only the exact values `dev` and `prod` serve, with no trimming and no case-folding (`DEV` and `prod ` fail). Any other value fails the boot.
- Read no flick value from a dotenv file or from AWS. The process environment alone selects the plane.

## Dev plane

- Merge in this order: dotenv file values first, process environment second. The process environment wins per key, including an exported empty value.
- Read the default dotenv file from `infra/.env` relative to the working directory. A missing default file is an empty plane; boot continues on environment values alone. `make run` sources `infra/environments/.env` into the shell and compose injects that file through `env_file`; those injections mask the default path, and a direct `go run ./cmd/scheduler` reads no env file unless `infra/.env` exists.

## Dotenv grammar

- Trim each line. Skip blank lines and lines starting with `#`. Split on the first `=`. Trim the key and the value.
- Drop blank keys and blank values. The last assignment wins. Fail the boot on a line without `=`, naming the line number.
- Strip no quotes, handle no `export` prefix, and strip no inline comment. The value is the raw text after the first `=`, trimmed.

## Prod plane

- Fetch the Secrets Manager blob first. Fetch the SSM parameter tree second. Each fetch runs once, at construction.
- Treat the planes as disjoint. Compare keys case-insensitively across the two fetches. Fail the boot on any overlap and name the colliding keys, lowercased and sorted.
- Merge blob and tree values by original-case key after the overlap check. Read no process environment value into the prod plane except `ENV_TYPE` selection and AWS bootstrap resolution.
- Read the secrets blob under `detectai/scheduler/secrets` as one JSON object of string values. A missing `SecretString`, non-JSON content, a non-object value, or a non-string entry fails the fetch.
- Read SSM under prefix `/detectai/scheduler/`, recursive, with decryption off, following pagination to the end. Strip the prefix from each parameter name. Reject any `SecureString` entry; secrets belong in the blob.

## Bootstrap variables

- Resolve AWS region, endpoint overrides, and credentials through the SDK default chain. Plane code reads none of them directly. Require a resolved region for a prod boot; an empty region fails with `AWS_REGION` named. Endpoint overrides stay bootstrap data, never plane data.

## Resolve defaults

Defaults live in `internal/config/constants.go`. `Resolve` starts from them and overrides per key.

| Knob | Default |
|---|---|
| `PORT` | 8095 |
| `DRAIN_TIMEOUT` | 5s |
| `JOB_TIMEOUT` | 30s |
| `PAYMENT_BATCH_TIMEOUT` | 90s |
| `SESSION_CLEANUP_BATCH_LIMIT` | 1000 |
| `PAYMENT_SWEEP_BATCH_LIMIT` | 1000 |
| `PAYMENT_EVENTS_CLEANUP_BATCH_LIMIT` | 1000 |
| `PAYMENT_BATCH_LIMIT` | 100 |
| `PAYMENT_EVENTS_OLDER_THAN` | 168h |
| `PAYMENT_BATCH_LEASE` | 120s |
| `PADDLE_ENVIRONMENT` | `sandbox` |
| `OTEL_SERVICE_NAME` | `scheduler` |
| `OTEL_SERVICE_VERSION` | `dev` |
| `OTEL_TRACE_SAMPLE_RATIO` | 1.0 |

## Fail-fast rules

Stop the boot on:
- A present `PORT` that is blank, non-numeric, or outside 1–65535.
- `DRAIN_TIMEOUT`, `JOB_TIMEOUT`, `PAYMENT_BATCH_TIMEOUT`, `PAYMENT_EVENTS_OLDER_THAN`, or `PAYMENT_BATCH_LEASE` present but not a positive Go duration. A present blank value fails; there is no duration fallback to default.
- `PAYMENT_BATCH_TIMEOUT` greater than or equal to `PAYMENT_BATCH_LEASE`, so claimed events are not reclaimed mid-call.
- `USERS_BASE_URL` missing, or not an `http`/`https` URL with a host; `USERS_API_KEY` missing, blank after trim, or under 16 characters after trim.
- `PADDLE_ENVIRONMENT` present, non-blank after trim, and neither `sandbox` nor `production`.
- `OTEL_EXPORTER_OTLP_ENDPOINT` set with `NEW_RELIC_LICENSE_KEY` under 16 characters; `OTEL_TRACE_SAMPLE_RATIO` outside `(0, 1]`, including `NaN` and infinities.
- An invalid non-empty cron spec — raised at scheduler construction, not in `Resolve`. See [jobs](jobs.md).

## Fail-closed-to-default rules

Fall back to the default, with no boot error, for the four batch limits and `PAYMENT_BATCH_LIMIT` when the value is missing, blank, unparsable, under 1, or over 10000. A blank `PADDLE_ENVIRONMENT` keeps `sandbox`. A blank OTel endpoint means unset; blank `OTEL_SERVICE_NAME` and `OTEL_SERVICE_VERSION` keep the defaults. Trimmed-empty specs mean unset.

## Precedence and order

- Resolve fields in this order: `PORT`, `DRAIN_TIMEOUT`, `USERS_BASE_URL`, `USERS_API_KEY`, `PADDLE_ENVIRONMENT`, the four durations, the batch-timeout-before-lease check, the batch limits, the four specs, observability keys. Boot errors report the first failing field in that order.
- Trim `USERS_BASE_URL` and strip one trailing slash from the parsed URL. Trim the API key, the environment, specs, and OTel string fields before use. Ignore plane keys with no `Config` field; unknown keys never fail `Resolve`.

## Credential and environment-match rules

- `USERS_API_KEY` is mandatory in every plane, after trim, at 16 characters or more. Failures never echo the attempted value. The trimmed value serves.
- The scheduler `USERS_API_KEY` must have the same value as the users service `API_KEY`. The client sends it as `x-api-key` on every call and nothing verifies the equality at boot; a mismatch surfaces as users 401s on the first firing. Seed both from the same source through Orbit.
- The sweep sends the resolved `PADDLE_ENVIRONMENT` (`sandbox` default). It must match the users service environment for the deployment. The scheduler cannot read the users config; treat a mismatch as a seeding error, not a code path.

## Error and provisioning rules

- Wrap every config failure once in `*config.ConfigError` at `Load`. The process exits on that error; Lambda returns it on every invocation. Echo the offending raw value for `PORT`, durations, `USERS_BASE_URL`, environment, and sample ratio — never a credential value.
- Seed the prod planes through Orbit against the config stack. The `iac` skill owns the driver, the verbs, and key placement. This service enforces disjointness only. Register with `make env` locally, then seed; restart after any seeding change.

[Back to the briefing](../SKILL.md)
