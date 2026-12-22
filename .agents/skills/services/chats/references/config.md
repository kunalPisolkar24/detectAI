# Config: flick, planes, Resolve contract, and bootstrap variables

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
- Read the secrets blob under `detectai/chats/secrets` as one JSON object of string values, holding `API_KEY`, `MONGO_URI`, and `NEW_RELIC_LICENSE_KEY`. A missing `SecretString`, non-JSON content, a non-object value, or a non-string entry fails the fetch.
- Read SSM under prefix `/detectai/chats/`, recursive, with decryption off, following pagination to the end. Strip the prefix from each parameter name. Reject any `SecureString` entry; secrets belong in the blob. Plain keys include `REDIS_ENDPOINT`, `MONGO_DATABASE`, `PORT`, `DRAIN_TIMEOUT`, `LOCK_TTL`, and the rate-limit and OTel settings.

## Bootstrap variables

- Resolve AWS region, endpoint overrides, and credentials through the SDK default chain. Plane code reads none of them directly. Require a resolved region for a prod boot; an empty region fails with `AWS_REGION` named in the message.

## Resolve defaults

Defaults live in `internal/config/constants.go`. `Resolve` starts from them and overrides per key.

| Knob | Default |
|---|---|
| `PORT` / `DRAIN_TIMEOUT` | 8090 / 10s |
| `MONGO_DATABASE` / `LOCK_TTL` | `chat_db` / 10s |
| `MONGO_MAX_POOL_SIZE` / `MONGO_MIN_POOL_SIZE` | 10 / 2 |
| `MONGO_MAX_CONN_IDLE_TIME` / `MONGO_CONNECT_TIMEOUT` / `MONGO_SERVER_SELECTION_TIMEOUT` | 30m / 5s / 5s |
| `REDIS_POOL_SIZE` / `REDIS_MIN_IDLE_CONNS` | 10 / 2 |
| `REDIS_CONN_MAX_IDLE_TIME` / `REDIS_POOL_TIMEOUT` / `REDIS_DIAL_TIMEOUT` / `REDIS_READ_TIMEOUT` / `REDIS_WRITE_TIMEOUT` | 30m / 4s / 5s / 3s / 3s |
| `RATE_LIMIT_READ_MAX` / `RATE_LIMIT_CREATE_MAX` / `RATE_LIMIT_WRITE_MAX` | 600 / 10 / 60 |
| `OTEL_SERVICE_NAME` / `OTEL_SERVICE_VERSION` / `OTEL_TRACE_SAMPLE_RATIO` | `chats` / `dev` / 1.0 |

## Fail-fast rules

Stop the boot on:

- A present `PORT` that is blank, non-numeric, or outside 1–65535.
- `API_KEY` missing, or under 16 characters after trim. The trimmed key is the credential.
- `MONGO_URI` missing, or not shaped `mongodb://` or `mongodb+srv://`.
- `REDIS_ENDPOINT` missing, or not shaped `redis://` or `rediss://`. A malformed URL beyond the prefix check fails later, in cache setup.
- A rate-limit max that is present, non-blank, non-integer, or non-positive.
- A Mongo/Redis pool count (`MONGO_MAX_POOL_SIZE`, `MONGO_MIN_POOL_SIZE`, `REDIS_POOL_SIZE`, `REDIS_MIN_IDLE_CONNS`) present, non-blank, non-integer, or non-positive; a pool duration (`MONGO_MAX_CONN_IDLE_TIME`, `MONGO_CONNECT_TIMEOUT`, `MONGO_SERVER_SELECTION_TIMEOUT`, `REDIS_CONN_MAX_IDLE_TIME`, `REDIS_POOL_TIMEOUT`, `REDIS_DIAL_TIMEOUT`, `REDIS_READ_TIMEOUT`, `REDIS_WRITE_TIMEOUT`) present and unparsable or non-positive; `MONGO_MIN_POOL_SIZE` above `MONGO_MAX_POOL_SIZE` or `REDIS_MIN_IDLE_CONNS` above `REDIS_POOL_SIZE`. Absent/blank pool counts fall back to defaults.
- `LOCK_TTL` present and non-blank but unparsable or non-positive, or not exceeding the resolved `MONGO_SERVER_SELECTION_TIMEOUT` by at least 1s.
- `OTEL_EXPORTER_OTLP_ENDPOINT` set with `NEW_RELIC_LICENSE_KEY` under 16 characters.
- `OTEL_TRACE_SAMPLE_RATIO` present and outside `(0, 1]`, including `NaN` and infinities. A present blank ratio fails.

## Fail-closed-to-default rules

Fall back to the default, with no boot error, when `DRAIN_TIMEOUT` is blank, unparsable, zero, or negative; when `MONGO_DATABASE`, `OTEL_SERVICE_NAME`, or `OTEL_SERVICE_VERSION` is missing or blank; when a rate-limit max is missing or blank; when a pool count is missing or blank; and when `LOCK_TTL` is missing or blank.

An unreachable Redis is neither: `Resolve` accepts the shaped endpoint, cache setup logs the failed diagnostic ping, and the service boots on Mongo alone. See [data](data.md).

## Precedence and error rules

- Resolve fields in this order: `PORT`, `DRAIN_TIMEOUT`, observability, Mongo, Redis, `API_KEY`, rate limits, `LOCK_TTL`. Boot errors report the first failing field in that order.
- Wrap every config failure once in `*config.ConfigError` at `Load`. The process exits on that error.
- Never echo a credential value in an error. `API_KEY`, `MONGO_URI`, and `NEW_RELIC_LICENSE_KEY` failures name the key and the rule only. Raw values may be echoed for `PORT`, the sample ratio, and rate-limit maxes.
- Ignore plane keys with no `Config` field. Unknown keys never fail `Resolve`.
- Error text names the Orbit apply command for plane fixes (`orbit apply --plane <floci|aws> chats-secrets`; invocation per the `orbit` skill). No `make secrets-*` target exists.

## Provisioning

- Seed the prod planes through Orbit against the `chats-secrets` component. The `orbit` skill owns the driver and the verbs: `check` validates with no terraform, `plan` previews, `apply` seeds and verifies (auto-approved on floci, `--yes` on real AWS), and `verify` compares by fingerprint and length only.
- Restart after any seeding change. Each plane fetch runs once at boot.

[Back to the briefing](../SKILL.md)
