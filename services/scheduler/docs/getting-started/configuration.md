# Configuration

Resolved **once at boot** from one plane, then frozen. A change needs a restart.

## Plane flick

`ENV_TYPE`, read from the process environment only, before any plane loads:

| `ENV_TYPE` | Plane |
|------------|-------|
| `dev` (default when unset) | developer plane |
| `prod` | AWS plane |
| anything else | boot fails |

## Developer plane

Merges two sources, process environment winning:

1. **`infra/environments/.env`** — created by `make env` from the committed template. Path is relative to the working directory: run from `services/scheduler/`. No env var overrides the path. Missing file at the default path = empty plane (values come from the environment); malformed file = boot fails naming the line. Grammar: `KEY=VALUE` lines, `#` comments and blank lines skipped, blank values dropped, last assignment wins.
2. **Process environment** — so a container (compose `env_file`) or a test needs no file at all. `make run` sources the file into the shell first, so on that path env and file already agree.

The file is parsed in memory; nothing writes `os.Environ`.

## Prod plane

`ProdSource` fetches two disjoint AWS sources once at boot, secrets first:

- **Secrets Manager** — JSON blob `detectai/scheduler/secrets` (string values only): `USERS_API_KEY`, `NEW_RELIC_LICENSE_KEY`.
- **SSM parameters** — plain `String` parameters under `/detectai/scheduler/` (recursive, paged, prefix stripped; a `SecureString` there fails the boot).

Process env never reaches this plane (except the AWS bootstrap vars below). A key present in **both** sources (case-insensitive) fails the boot. Seeding after boot is invisible until restart. Seeding is Orbit's job — see [Secrets](../guides/secrets.md).

**Seeded subset:** the Orbit component seeds only the keys listed in [Secrets](../guides/secrets.md). `PADDLE_ENVIRONMENT` and the four `*_SPEC` keys are not seeded, so in prod `PADDLE_ENVIRONMENT` keeps its `sandbox` default and service mode registers no cron jobs unless the values are added to the SSM tree.

## Every key

| Key | Controls | Default | Bad value |
|-----|----------|---------|-----------|
| `ENV_TYPE` | plane flick (process env only) | `dev` | **boot fails** |
| `PORT` | listen port (service mode) | 8095 | **boot fails** outside 1–65535 |
| `DRAIN_TIMEOUT` | SIGTERM drain budget | `5s` | **boot fails** (unparsable or ≤ 0) |
| `USERS_BASE_URL` | users service base (http/https) | — | **boot fails** (missing/malformed) |
| `USERS_API_KEY` | outbound `x-api-key` (= users `API_KEY`) | — | **boot fails** unless ≥ 16 chars |
| `PADDLE_ENVIRONMENT` | sweep `environment` field | `sandbox` | **boot fails** unless blank, `sandbox`, or `production` |
| `JOB_TIMEOUT` | timeout for 3 of 4 jobs | `30s` | **boot fails** (unparsable or ≤ 0) |
| `PAYMENT_BATCH_TIMEOUT` | timeout for `payment-events-process` | `90s` | **boot fails**; also fails when ≥ `PAYMENT_BATCH_LEASE` |
| `PAYMENT_BATCH_LEASE` | `lease` sent to users | `120s` | **boot fails** (unparsable or ≤ 0) |
| `SESSION_CLEANUP_BATCH_LIMIT` | `batchLimit` | 1000 | falls back to default |
| `PAYMENT_SWEEP_BATCH_LIMIT` | `batchLimit` | 1000 | falls back to default |
| `PAYMENT_EVENTS_CLEANUP_BATCH_LIMIT` | `batchLimit` | 1000 | falls back to default |
| `PAYMENT_EVENTS_OLDER_THAN` | `olderThan` retention | `168h` | **boot fails** (unparsable or ≤ 0) |
| `PAYMENT_BATCH_LIMIT` | `batchLimit` | 100 | falls back to default |
| `SESSION_CLEANUP_SPEC` | cron spec for `session-cleanup` | unset → never fired by cron | invalid spec **fails the boot** at scheduler setup |
| `PAYMENT_SWEEP_SPEC` | cron spec for `payment-sweep` | unset | same |
| `PAYMENT_EVENTS_CLEANUP_SPEC` | cron spec for `payment-events-cleanup` | unset | same |
| `PAYMENT_BATCH_SPEC` | cron spec for `payment-events-process` | unset | same |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | observability gate | unset → nothing emitted | set without a valid license key → **boot fails** |
| `NEW_RELIC_LICENSE_KEY` | OTLP ingest key (`api-key` header) | unset | demanded (≥ 16 chars) only when endpoint set |
| `OTEL_SERVICE_NAME` | resource `service.name` | `scheduler` | blank → default |
| `OTEL_SERVICE_VERSION` | resource `service.version` | `dev` | blank → default |
| `OTEL_TRACE_SAMPLE_RATIO` | trace sampling, (0, 1] | 1.0 | **boot fails** (NaN included) |
| `LOG_LEVEL` | zap log level (`debug`, `info`, `warn`, `error`) | `info` | blank keeps default; anything else → **boot fails** |

Batch limits fall back to their default when missing, blank, unparsable, < 1, or > 10000. Unknown keys are ignored. `*_SPEC` values are only trimmed by `Resolve` — cron validates them when the scheduler is built. Durations are Go durations (`30s`, `168h`, …).

## Bootstrap keys (not plane config)

Read by the AWS SDK / Orbit / compose, never by `Resolve`. Legitimate in the template — do not delete:

| Key | Read by |
|-----|---------|
| `AWS_REGION` | AWS SDK default chain; the prod plane fails without a region |
| `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`, `AWS_SESSION_TOKEN` | ambient SDK credentials (template values are local placeholders) |
| `AWS_ENDPOINT_URL_SECRETS_MANAGER`, `AWS_ENDPOINT_URL_SSM` | SDK endpoint overrides (local emulator in the template) |
| `SECRET_RECOVERY_WINDOW` (commented in template) | Orbit / `iac/config` secrets seeding (0 emulator, 7–30 prod) |

## How a boot resolves

```mermaid
graph TB
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev (default)"| DEV["dev plane:<br/>process env wins over infra/environments/.env"]
    FLICK -->|"prod"| PROD["prod plane:<br/>secrets blob + SSM tree, fetched once"]
    FLICK -->|"anything else"| DIE["boot fails: unknown flick"]
    DEV --> RESOLVE{"Resolve field by field"}
    PROD --> RESOLVE
    RESOLVE -->|"URL/key malformed or short,<br/>bad duration, PORT out of range,<br/>batch timeout ≥ lease, ratio outside (0, 1]"| FAIL["boot fails fast:<br/>named error, value never echoed"]
    RESOLVE -->|"a batch limit unreadable<br/>or out of range"| SAFE["the safe default wins"]
    RESOLVE -->|"every value legal"| READY["frozen for the<br/>process lifetime"]
    DIE --> END(["end"])
    FAIL --> END
    SAFE --> END
    READY --> END
```

## Plane types

```mermaid
classDiagram
    class Source {
        <<interface>>
        +Get(key)
    }
    class DevSource {
        -values: map
        +Get(key)
    }
    class ProdSource {
        -values: map
        +Get(key)
    }
    class Plane {
        <<interface>>
        +Fetch()
    }
    class DotEnvAdapter {
        -values: map
        +Fetch()
    }
    class SecretsManagerAdapter {
        -client
        -name: string
        +Fetch()
    }
    class ParameterStoreAdapter {
        -client
        +Fetch()
    }
    class AWSClientFactory {
        -base: aws.Config
        +NewSecretsManagerAdapter()
        +NewParameterStoreAdapter()
    }
    Source <|.. DevSource
    Source <|.. ProdSource
    Plane <|.. SecretsManagerAdapter
    Plane <|.. ParameterStoreAdapter
    DevSource o--> DotEnvAdapter : process env wins over the file
    ProdSource o--> SecretsManagerAdapter : secrets fetched first
    ProdSource o--> ParameterStoreAdapter : the SSM tree completes
    AWSClientFactory ..> SecretsManagerAdapter : clients stay method-local
    AWSClientFactory ..> ParameterStoreAdapter
    note for DevSource "the file parses once in memory - nothing ever writes os.environ"
    note for ProdSource "one fetch per plane at boot - keys seeded on both planes fail the boot, and a process-env stray cannot leak in"
    note for SecretsManagerAdapter "one GetSecretValue on detectai/scheduler/secrets - a JSON blob of env-named keys, string values only"
    note for ParameterStoreAdapter "paged GetParametersByPath under /detectai/scheduler/ - prefix-stripped, plain String entries only"
    note for AWSClientFactory "region and credentials resolve once through the SDK default chain - never config fields"
```

Config errors are wrapped in `config.ConfigError`. The sweep's `PADDLE_ENVIRONMENT` must match the users service environment.
