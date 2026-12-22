# Config: flick, planes, Resolve contract, and environment-match rules

Use this file for config changes and refused-boot diagnosis. Config resolves once at boot. A running process never re-reads a plane.

## The flick

- Read `ENV_TYPE` from the process environment only. Unset or empty returns `dev`. Only the exact values `dev` and `prod` serve, with no trimming and no case-folding. Any other value fails the boot.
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
- Read the secrets blob under `detectai/users/secrets` as one JSON object of string values. A missing `SecretString`, non-JSON content, a non-object value, or a non-string entry fails the fetch. Error text names the expected homes: `DATABASE_URL` and `API_KEY` in the secrets plane.
- Read SSM under prefix `/detectai/users/`, recursive, with decryption off, following pagination to the end. Strip the prefix from each parameter name. Reject any `SecureString` entry; secrets belong in the blob. Error text names `REDIS_ENDPOINT` and `GOOGLE_CLIENT_ID` in the SSM plane.

## Bootstrap variables

- Resolve AWS region, endpoint overrides, and credentials through the SDK default chain. Plane code reads none of them directly. Require a resolved region for a prod boot; an empty region fails with `AWS_REGION` named in the message.

## Resolve defaults

Defaults live in `internal/config/constants.go`. `Resolve` starts from them and overrides per key.

| Knob | Default |
|---|---|
| `PORT` / `DRAIN_TIMEOUT` / `QUERY_TIMEOUT` / `LOCK_TTL` | 8090 / 5s / 3s / 10s |
| `SESSION_TTL` / `SESSION_MAX_LIFETIME` | 168h / 336h |
| `RATE_LIMIT_READ_MAX` / `RATE_LIMIT_WRITE_MAX` / `USAGE_DAILY_LIMIT` | 120 / 20 / 100 |
| `CHATS_TIMEOUT` / `INFERENCE_TIMEOUT` / `PADDLE_TIMEOUT` | 10s / 60s / 10s |
| `POSTGRES_MAX_CONNS` / `POSTGRES_MIN_IDLE_CONNS` | 10 / 2 |
| `POSTGRES_MAX_CONN_IDLE_TIME` / `POSTGRES_MAX_CONN_LIFETIME` / `POSTGRES_HEALTH_CHECK_PERIOD` / `POSTGRES_CONNECT_TIMEOUT` | 30m / 1h / 1m / 5s |
| `REDIS_POOL_SIZE` / `REDIS_MIN_IDLE_CONNS` | 10 / 2 |
| `REDIS_CONN_MAX_IDLE_TIME` / `REDIS_POOL_TIMEOUT` / `REDIS_DIAL_TIMEOUT` / `REDIS_READ_TIMEOUT` / `REDIS_WRITE_TIMEOUT` | 30m / 4s / 5s / 3s / 3s |
| `OTEL_SERVICE_NAME` / `OTEL_SERVICE_VERSION` / `OTEL_TRACE_SAMPLE_RATIO` | `users` / `dev` / 1.0, applied at OTel boot when blank |

## Fail-fast rules

Stop the boot on:

- A present `PORT` that is blank, non-numeric, or outside 1–65535.
- `DATABASE_URL` missing, or not shaped `postgres://` / `postgresql://`. `REDIS_ENDPOINT` missing, or not shaped `redis://` / `rediss://` (a malformed URL beyond the prefix fails later, in cache setup).
- `API_KEY` missing, or under 16 characters after trim (the trimmed key is the credential). `GOOGLE_CLIENT_ID` missing or blank — it is the audience every Google ID token must name.
- `QUERY_TIMEOUT`, `SESSION_TTL`, `SESSION_MAX_LIFETIME`, `LOCK_TTL`, `CHATS_TIMEOUT`, `INFERENCE_TIMEOUT`, or `PADDLE_TIMEOUT` present in the merged plane and unparsable or non-positive; a duration key never falls back once present-but-invalid (a blank dotenv line is dropped before it can arrive). `SESSION_MAX_LIFETIME` below `SESSION_TTL`, or `LOCK_TTL` not exceeding `QUERY_TIMEOUT` by at least 1s, also fails.
- A rate-limit max that is present, non-blank, non-integer, or non-positive.
- A Postgres/Redis pool count (`POSTGRES_MAX_CONNS`, `POSTGRES_MIN_IDLE_CONNS`, `REDIS_POOL_SIZE`, `REDIS_MIN_IDLE_CONNS`) present, non-blank, non-integer, or non-positive; a pool duration (`POSTGRES_MAX_CONN_IDLE_TIME`, `POSTGRES_MAX_CONN_LIFETIME`, `POSTGRES_HEALTH_CHECK_PERIOD`, `POSTGRES_CONNECT_TIMEOUT`, `REDIS_CONN_MAX_IDLE_TIME`, `REDIS_POOL_TIMEOUT`, `REDIS_DIAL_TIMEOUT`, `REDIS_READ_TIMEOUT`, `REDIS_WRITE_TIMEOUT`) present and unparsable or non-positive; `POSTGRES_MIN_IDLE_CONNS` above `POSTGRES_MAX_CONNS` or `REDIS_MIN_IDLE_CONNS` above `REDIS_POOL_SIZE`. Absent/blank pool counts fall back to defaults.
- `GEO_TRACKING_ENABLED` present and non-boolean, or enabled with `IPGEOLOCATION_API_KEY` blank. A downstream pair half-set: `CHATS_URL` without `CHATS_API_KEY`, `INFERENCE_URL` without `INFERENCE_API_KEY`, a key under 16 characters, or a URL that is not `http://`/`https://` with a host.
- `PADDLE_API_KEY` present, non-blank, and under 16 characters; `PADDLE_ENVIRONMENT` present, non-blank, and neither `sandbox` nor `production`. `USAGE_DAILY_LIMIT` present and non-integer or negative (zero is valid and means unlimited).
- `OTEL_EXPORTER_OTLP_ENDPOINT` set with `NEW_RELIC_LICENSE_KEY` under 16 characters.
- `OTEL_TRACE_SAMPLE_RATIO` present and outside `(0, 1]`, including `NaN` and infinities. A present blank ratio fails.

## Fail-closed-to-default rules

Fall back to the default, with no boot error, when `DRAIN_TIMEOUT` is blank, unparsable, zero, or negative; when a rate-limit max is missing or blank; when `OTEL_SERVICE_NAME` or `OTEL_SERVICE_VERSION` is missing or blank; and when `PADDLE_ENVIRONMENT` is missing or blank (then `sandbox`). An unset downstream URL/key pair is neither: it installs the `Null` client. An unreachable Redis is neither: `Resolve` accepts the shaped endpoint, cache setup logs the failed diagnostic ping, and the service boots on Postgres alone. See [data](data.md).

## Precedence and error rules

- Resolve fields in this order: `PORT`, `DRAIN_TIMEOUT`, database, Redis, `API_KEY`, `GOOGLE_CLIENT_ID`, query/session/lock durations with their cross-checks, rate limits, geo, downstreams, Paddle, usage limit, observability. Boot errors report the first failing field in that order.
- Wrap every config failure once in `*config.ConfigError` at `Load`. The process exits on that error.
- Never echo a credential value in an error. `API_KEY`, `DATABASE_URL`, downstream keys, `PADDLE_API_KEY`, and `NEW_RELIC_LICENSE_KEY` failures name the key and the rule only. Raw values may be echoed for `PORT`, durations, the sample ratio, and rate-limit maxes.
- Ignore plane keys with no `Config` field. Unknown keys never fail `Resolve`.
- Error text names the Orbit apply command for plane fixes (`orbit apply --plane <floci|aws> users-secrets`; invocation per the `orbit` skill). No `make secrets-*` target exists.

## Environment-match rules

- The scheduler's `USERS_API_KEY` and the workers' `USERS_API_KEY` must equal this service's `API_KEY`; there is no per-caller key.
- `PADDLE_ENVIRONMENT` here is the entitlement environment. The scheduler's sweep environment and the workers' ingest environment must name the same value, or sweeps and premium checks silently address the other environment's rows.
- Downstream keys are directional: `CHATS_API_KEY` must equal the chats service `API_KEY`, and `INFERENCE_API_KEY` must equal the inference service `API_KEY`, because this service presents them outbound.

## Provisioning

- Seed the prod planes through Orbit against the config stack. The `orbit` skill owns the driver and the verbs: `check` validates with no terraform, `plan` previews, `apply` seeds and verifies (auto-approved on floci, `--yes` on real AWS), and `verify` compares by fingerprint and length only.
- Restart after any seeding change. Each plane fetch runs once at boot.

[Back to the briefing](../SKILL.md)
