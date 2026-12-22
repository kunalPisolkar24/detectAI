# Configuration

Resolved once at boot from one plane, then frozen. No request re-reads config; a change needs a restart.

## The plane flick

`ENV_TYPE` (read from the process environment before any plane loads) selects the plane:

| `ENV_TYPE` | Plane |
|------------|-------|
| `dev` (default when unset) | developer plane (below) |
| `prod` | AWS plane (below) |
| anything else | **boot fails** |

## Developer plane (dev)

`DevSource` merges two sources, **process environment winning** over the file:

- File: `infra/environments/.env`, relative to the working directory the process starts in (run from `services/users/`). Created by `make env` from the committed template; compose feeds the same file to containers via `env_file`. There is no override env var for the path — boot always passes the default path.
- Process environment — so containers and test runs can supply everything with no file. `make run` also sources the file into the shell before `go run`, so both readings agree.

A missing default file is an empty plane (values must then come from the environment); a malformed line fails the boot; an explicitly named missing file also fails (only tests use that path). Blank `KEY=` entries are dropped, last assignment wins, keys/values are trimmed, and nothing ever writes `os.environ`.

Telemetry in dev: the template sets `OTEL_EXPORTER_OTLP_ENDPOINT=https://otlp.eu01.nr-data.net` with a dummy license key, so `make env` boots **wire** OTel (exports fail silently batch-wise; nothing fails the RPC). Comment the endpoint out (or blank it) to run dark.

## Prod plane (prod)

`ProdSource` fetches two disjoint AWS sources once at boot; process env and dotenv never reach it (except `ENV_TYPE` itself, which selects the plane):

- **Secrets Manager** — JSON blob `detectai/users/secrets`, string values only (`internal/config/adapters/constants.go`: `SecretsName`)
- **SSM** — plain `String` parameters under `/detectai/users/`, paged, prefix-stripped (`SSMPrefix`); a `SecureString` entry is refused

A key present in **both** sources (compared case-insensitively) fails the boot. `AWS_REGION` is the one bootstrap variable (the factory fails the prod boot without it; it is never a `Config` field, and credentials/endpoint overrides stay ambient SDK concerns — see table at the end). A key seeded after boot stays invisible until restart. The key split Orbit declares (`users-secrets`) vs what the code reads: [Secrets](../guides/secrets.md).

## Every key

Unknown keys are ignored. The credential, the two store endpoints, and the Google audience have no safe default — absence stops the boot.

| Key | What it controls | Default | Bad value behavior |
|-----|------------------|---------|--------------------|
| `ENV_TYPE` | plane selection | `dev` | **boot fails** |
| `PORT` | listen port | 8090 | **boot fails** outside 1–65535 |
| `DRAIN_TIMEOUT` | graceful drain on SIGTERM | 5s | falls back to default |
| `DATABASE_URL` | Postgres DSN (carries credentials) | — | **boot fails** unless `postgres://` or `postgresql://` |
| `REDIS_ENDPOINT` | Redis address | — | **boot fails** unless `redis://` or `rediss://`; `rediss://` needs no password |
| `POSTGRES_MAX_CONNS` | Postgres pool ceiling per instance | 10 | **boot fails** on non-positive/non-integer, or below `POSTGRES_MIN_IDLE_CONNS` |
| `POSTGRES_MIN_IDLE_CONNS` | Postgres connections kept warm | 2 | **boot fails** on non-positive/non-integer, or above `POSTGRES_MAX_CONNS` |
| `POSTGRES_MAX_CONN_IDLE_TIME` | idle Postgres connection lifetime | 30m | **boot fails** unless positive duration |
| `POSTGRES_MAX_CONN_LIFETIME` | max Postgres connection age | 1h | **boot fails** unless positive duration |
| `POSTGRES_HEALTH_CHECK_PERIOD` | idle-connection health-check interval | 1m | **boot fails** unless positive duration |
| `POSTGRES_CONNECT_TIMEOUT` | Postgres dial timeout | 5s | **boot fails** unless positive duration |
| `REDIS_POOL_SIZE` | Redis pool size per node (cluster) | 10 | **boot fails** on non-positive/non-integer, or below `REDIS_MIN_IDLE_CONNS` |
| `REDIS_MIN_IDLE_CONNS` | Redis connections kept warm | 2 | **boot fails** on non-positive/non-integer, or above `REDIS_POOL_SIZE` |
| `REDIS_CONN_MAX_IDLE_TIME` | idle Redis connection lifetime | 30m | **boot fails** unless positive duration |
| `REDIS_POOL_TIMEOUT` | wait for a free Redis connection | 4s | **boot fails** unless positive duration |
| `REDIS_DIAL_TIMEOUT` | Redis dial timeout | 5s | **boot fails** unless positive duration |
| `REDIS_READ_TIMEOUT` | Redis socket read timeout | 3s | **boot fails** unless positive duration |
| `REDIS_WRITE_TIMEOUT` | Redis socket write timeout | 3s | **boot fails** unless positive duration |
| `API_KEY` | service credential on every RPC | — | **boot fails** unless trimmed value ≥ 16 chars |
| `GOOGLE_CLIENT_ID` | expected Google ID-token audience | — | **boot fails** when unset/blank |
| `SESSION_TTL` | session idle lifetime, sliding on touch | 168h (7d) | **boot fails** unless positive duration |
| `SESSION_MAX_LIFETIME` | absolute session cap from creation | 336h (14d) | **boot fails** unless positive and ≥ `SESSION_TTL` |
| `QUERY_TIMEOUT` | per-query budget on cached repo reads | 3s | **boot fails** unless positive duration |
| `LOCK_TTL` | cache-fill lock lifetime | 10s | **boot fails** unless > `QUERY_TIMEOUT` + 1s |
| `RATE_LIMIT_READ_MAX` | read-scope budget/minute | 120 | **boot fails** on ≤0 or non-integer (blank → default) |
| `RATE_LIMIT_WRITE_MAX` | write-scope budget/minute | 20 | **boot fails** on ≤0 or non-integer (blank → default) |
| `GEO_TRACKING_ENABLED` | IPGeolocation session enrichment | `false` | **boot fails** on non-boolean |
| `IPGEOLOCATION_API_KEY` | geo provider key | unset (no geo) | **boot fails** when geo is enabled and it is blank |
| `CHATS_URL` + `CHATS_API_KEY` | chats facade downstream | both unset → `Null` client | **boot fails** when only one is set, key < 16 chars, or URL is not `http(s)://` with a host |
| `CHATS_TIMEOUT` | per-call chats budget | 10s | **boot fails** unless positive duration |
| `INFERENCE_URL` + `INFERENCE_API_KEY` | inference facade downstream | both unset → `Null` client | same pair rules as chats |
| `INFERENCE_TIMEOUT` | `Detect` call budget (streaming sets none) | 60s | **boot fails** unless positive duration |
| `PADDLE_API_KEY` | Paddle Billing API key | unset → `Null` client | **boot fails** when set and < 16 chars |
| `PADDLE_ENVIRONMENT` | premium/entitlement environment | `sandbox` | **boot fails** unless `sandbox` or `production` |
| `PADDLE_TIMEOUT` | Paddle call budget (resume floors at 30s) | 10s | **boot fails** unless positive duration |
| `USAGE_DAILY_LIMIT` | free-plan analyses/day; 0 = unlimited | 100 | **boot fails** on negative or non-integer |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | observability gate | unset → nothing emitted | set without a ≥16-char license key → **boot fails** |
| `NEW_RELIC_LICENSE_KEY` | ingest key, sent as `api-key` header | unset | demanded only when the endpoint is set |
| `OTEL_SERVICE_NAME` | resource name on all signals | `users` | falls back to default |
| `OTEL_SERVICE_VERSION` | resource version | `dev` | falls back to default |
| `OTEL_TRACE_SAMPLE_RATIO` | trace sample fraction, `(0, 1]` | 1.0 | **boot fails** (NaN rejected) |
| `LOG_LEVEL` | Zap level for all log sinks: `debug`, `info`, `warn`, or `error` (case-insensitive) | `info` | **boot fails** on any other value |

Fail-fast: `DATABASE_URL`, `REDIS_ENDPOINT`, `API_KEY`, `GOOGLE_CLIENT_ID`, `SESSION_TTL`/`SESSION_MAX_LIFETIME`, `QUERY_TIMEOUT`, `LOCK_TTL`, both rate limits, the Postgres/Redis pool tunables, the downstream pairs, `PADDLE_ENVIRONMENT`, `USAGE_DAILY_LIMIT`, the OTel gate/ratio, and `LOG_LEVEL`. Absent or blank pool counts fall back to their defaults above; a present-but-invalid pool value fails. Fallback-to-default: `DRAIN_TIMEOUT`, blank `OTEL_SERVICE_NAME`/`OTEL_SERVICE_VERSION`. An unreachable Redis endpoint does **not** fail the boot — [Cache](../concepts/cache.md).

## How a boot resolves

```mermaid
graph TB
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev (default)"| DEV["dev plane:<br/>process env wins over infra/environments/.env"]
    FLICK -->|"prod"| PROD["prod plane:<br/>secrets blob + SSM tree, fetched once"]
    FLICK -->|"anything else"| DIE["boot fails: unknown flick"]
    DEV --> RESOLVE{"Resolve field by field"}
    PROD --> RESOLVE
    RESOLVE -->|"short credential, malformed URL,<br/>bad duration / limit / ratio"| FAIL["boot fails fast:<br/>named ConfigError"]
    RESOLVE -->|"malformed DRAIN_TIMEOUT,<br/>blank service name/version"| DEF["safe default wins"]
    RESOLVE -->|"every value legal"| READY["frozen for the<br/>process lifetime"]
    DIE --> END(["end: boot fails or config frozen"])
    FAIL --> END
    DEF --> READY
    READY --> END
```

## Config shapes

`Load`, `DeploymentFlick`, `Resolve` are package-level functions; the factory is a type.

### Composition root

```mermaid
classDiagram
    class Load {
        <<function>>
    }
    class DeploymentFlick {
        <<function>>
    }
    class ConfigFactory {
        +Create(flick)
    }
    class Source {
        <<interface>>
        +Get(key)
    }
    class Resolve {
        <<function>>
    }
    class Config
    Load --> DeploymentFlick : reads the flick
    Load --> ConfigFactory : Create selects the plane
    Load --> Resolve : Resolve over the source
    ConfigFactory ..> Source : hands the one plane back
    Resolve ..> Config : field by field, frozen for the process
    note for DeploymentFlick "unset resolves to dev - an unknown flick never serves"
    note for ConfigFactory "dev builds DotEnv + DevSource - prod goes through the AWSClientFactory pair"
    note for Resolve "Get never errors - an absent key is a normal result, parsing owns the verdict per field"
```

### Planes and adapters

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
    ProdSource o--> SecretsManagerAdapter : secrets blob first
    ProdSource o--> ParameterStoreAdapter : the SSM tree completes
    AWSClientFactory ..> SecretsManagerAdapter : clients stay method-local
    AWSClientFactory ..> ParameterStoreAdapter
    note for DevSource "the file parses once in memory - nothing ever writes os.environ"
    note for ProdSource "one fetch per plane at boot - a key in both AWS sources fails the boot, an env stray cannot leak in"
    note for SecretsManagerAdapter "one GetSecretValue on detectai/users/secrets - a JSON object of string values"
    note for ParameterStoreAdapter "paged GetParametersByPath under /detectai/users/ - plain String only, SecureString refused"
    note for AWSClientFactory "the region resolves once from AWS_REGION - credentials stay ambient"
```

### Typed fields and the one error

```mermaid
classDiagram
    class Resolve {
        <<function>>
    }
    class Config {
        +Port: int
        +DrainTimeout: Duration
        +APIKey: string
        +GoogleClientID: string
        +DatabaseURL: string
        +RedisEndpoint: string
        +SessionTTL: Duration
        +SessionMaxLifetime: Duration
        +QueryTimeout: Duration
        +LockTTL: Duration
        +RateLimitReadMax: int
        +RateLimitWriteMax: int
        +GeoTrackingEnabled: bool
        +IPGeolocationAPIKey: string
        +ChatsURL: string
        +InferenceURL: string
        +PaddleAPIKey: string
        +PaddleEnvironment: string
        +UsageDailyLimit: int
        +OTelEndpoint: string
        +NewRelicKey: string
    }
    class ConfigError {
        -cause: error
        +Error()
        +Unwrap()
    }
    Resolve ..> Config : field by field
    Resolve ..> ConfigError : flick, factory, and Resolve wrap here - nowhere else
    note for Config "defaults - 8090, 5s drain, 168h/336h sessions, 3s query, 10s lock, 120/20 rate budgets, 100/day, ratio 1"
    note for Config "the observability gate lives in OTelEndpoint alone - blank disables, set demands NewRelicKey"
    note for ConfigError "errors.Is reaches the cause through Unwrap - the boot logs one typed error and exits"
```

## Bootstrap variables (not Config fields)

Consumed by the AWS SDK / factories, never by `Resolve`. They ship in the template so `make run` sourcing and compose `env_file` carry them:

| Key | Role |
|-----|------|
| `AWS_REGION` | region every AWS client is built against; missing/empty fails the prod boot in the factory |
| `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` / `AWS_SESSION_TOKEN` | credential trio, SDK default chain |
| `AWS_ENDPOINT_URL_SECRETS_MANAGER` / `AWS_ENDPOINT_URL_SSM` | SDK endpoint overrides — the template points them at floci (`http://localhost:4566`); unset → region default |

`SECRET_RECOVERY_WINDOW` also ships in the template (commented). `Resolve` never reads it — it belongs to the Orbit seeding side (`TF_VAR_secret_recovery_window`), not the service.

## See also

- [Secrets](../guides/secrets.md) · [Quick Start](quickstart.md)
