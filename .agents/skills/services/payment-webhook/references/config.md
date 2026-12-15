# Config: flick, planes, Resolve contract, and bootstrap variables

Use this file for config changes and refused-boot diagnosis. Config resolves once at boot. A running process never re-reads a plane.

## The flick

- Read `ENV_TYPE` from the process environment only. Unset or empty returns `dev`. Only the exact values `dev` and `prod` serve. Any other value fails the boot.
- Apply no trimming and no case-folding to the flick. `DEV` and `prod ` fail.
- Read no flick value from a dotenv file or from AWS. The process environment alone selects the plane.

## Dev plane

- Merge in this order: dotenv file values first, process environment second. The process environment wins per key, including an exported empty value.
- Read the default dotenv file from `infra/environments/.env` relative to the working directory. A missing default file is an empty plane; boot continues on environment values alone. `make run` sources the same file into the shell and compose injects it through `env_file`; a direct `go run ./cmd/api` from the service root reads it when present.

## Dotenv grammar

- Trim each line. Skip blank lines and lines starting with `#`.
- Split on the first `=`. Trim the key and the value.
- Drop blank keys and blank values. The last assignment wins.
- Fail the boot on a line without `=`, naming the line number.
- Strip no quotes, handle no `export` prefix, and strip no inline comment. The value is the raw text after the first `=`, trimmed.

## Prod plane

- Fetch the Secrets Manager blob first. Fetch the SSM parameter tree second. Each fetch runs once, at construction.
- Treat the planes as disjoint. Compare keys case-insensitively across the two fetches. Fail the boot on any overlap and name the colliding keys.
- Merge blob and tree values by original-case key after the overlap check.
- Read no process environment value into the prod plane except `ENV_TYPE` selection and AWS bootstrap resolution.
- Read the secrets blob under `detectai/payment-webhook/secrets` as one JSON object of string values. A missing `SecretString`, non-JSON content, a non-object value, or a non-string entry fails the fetch.
- Read SSM under prefix `/detectai/payment-webhook/`, recursive, with decryption off, following pagination to the end. Strip the prefix from each parameter name. Reject any `SecureString` entry; secrets belong in the blob.

## Bootstrap variables

- Resolve AWS region, endpoint overrides, and credentials through the SDK default chain. Plane code reads none of them directly.
- Require a resolved region for a prod boot. An empty region fails with `AWS_REGION` named in the message. `QUEUE_URL` stays plane data; endpoint overrides stay bootstrap data.

## Resolve defaults

Defaults live in `internal/config/constants.go`. `Resolve` starts from them and overrides per key.

| Knob | Default |
|---|---|
| `PORT` | 8080 |
| `DRAIN_TIMEOUT` | 10s |
| `MAX_BODY_BYTES` | 1 MiB (1048576) |
| `PUBLISH_BUDGET` | 5s |
| `OTEL_SERVICE_NAME` | `payment-webhook` |
| `OTEL_SERVICE_VERSION` | `dev` |
| `OTEL_TRACE_SAMPLE_RATIO` | 1.0 |

## Fail-fast rules

Stop the boot on:

- A present `PORT` that is blank, non-numeric, or outside 1–65535.
- `PADDLE_WEBHOOK_SECRET` missing, blank after trim, or under 16 characters after trim. Trim the credential before the length check and before use; a padded secret serves trimmed.
- `QUEUE_URL` missing or malformed.
- `OTEL_EXPORTER_OTLP_ENDPOINT` set with `NEW_RELIC_LICENSE_KEY` under 16 characters.
- `OTEL_TRACE_SAMPLE_RATIO` outside `(0, 1]`, including `NaN` and infinities.

## Fail-closed-to-default rules

Fall back to the default, with no boot error, for `DRAIN_TIMEOUT`, `MAX_BODY_BYTES`, and `PUBLISH_BUDGET` when the value is blank, unparsable, zero, or negative.

## Precedence and clamps

- Resolve fields in this order: `PORT`, `DRAIN_TIMEOUT`, secret, `MAX_BODY_BYTES`, `QUEUE_URL`, `PUBLISH_BUDGET`, drain clamp, observability keys. Boot errors report the first failing field in that order.
- Clamp the drain after parsing: `DRAIN_TIMEOUT` rises to at least `PUBLISH_BUDGET` + 5s. An explicit short drain never shortens the floor.
- Require `QUEUE_URL` to parse with scheme `http` or `https`, a non-empty host, and at least two non-blank path segments, first and last. Any queue name passes. Boot checks no queue existence and no queue type.
- Treat a blank OTel endpoint as unset and drop any license key. Treat blank `OTEL_SERVICE_NAME` and `OTEL_SERVICE_VERSION` as unset and keep the defaults.
- Ignore plane keys with no `Config` field. Unknown keys never fail `Resolve`.

## Error rules

- Wrap every config failure once in `*config.ConfigError` at `Load`. The process exits on that error.
- Never echo a credential value in an error. Echo the offending raw value for `PORT`, `QUEUE_URL`, and sample ratio.

## Provisioning

- Seed the prod planes through Orbit against the config stack. The `orbit` skill owns the driver and verbs; the `iac-config` skill owns key placement. This service enforces disjointness only.
- Restart after any seeding change. Each plane fetch runs once at boot.

[Back to the briefing](../SKILL.md)
