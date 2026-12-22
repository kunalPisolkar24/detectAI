# Configuration

Resolved once at boot from one plane, then frozen. No request re-reads config; a change needs a restart.

## The plane flick

`ENV_TYPE` selects the plane:

| `ENV_TYPE` | Plane |
|------------|-------|
| `dev` (default when unset) | developer plane (below) |
| `prod` | AWS plane (below) |
| anything else | **boot fails** |

## Developer plane (dev)

`DevSource` merges two sources, **process environment winning** over the file:

- File: `infra/environments/.env`, relative to the working directory the process starts in (run from `services/chats/`). Created by `make env` from the committed template; compose feeds the same file to containers via `env_file`. There is no override env var for the path — boot always passes the default path.
- Process environment — so containers and test runs can supply everything with no file.

A missing default file is an empty plane (values must then come from the environment); a malformed line fails the boot; an explicitly named missing file also fails (only tests use that path). Blank `KEY=` entries are dropped.

Telemetry in dev: the template sets `OTEL_EXPORTER_OTLP_ENDPOINT=https://otlp.eu01.nr-data.net` with a dummy license key, so `make env` boots **wire** OTel (exports fail silently batch-wise; nothing fails the RPC). Comment the endpoint out (or blank it) to run dark.

## Prod plane (prod)

`ProdSource` fetches two disjoint AWS sources once at boot; process env and dotenv never reach it:

- **Secrets Manager** — JSON blob `detectai/chats/secrets` (`API_KEY`, `MONGO_URI`, `NEW_RELIC_LICENSE_KEY`)
- **SSM** — plain `String` parameters under `/detectai/chats/` (see [Secrets](../guides/secrets.md) for the key split, declared in repo-root `orbit.yaml`, component `chats-secrets`)

A key present in **both** sources fails the boot. `AWS_REGION` is the one bootstrap variable (SDK default chain builds clients against it; it is never a `Config` field, and credentials/endpoint overrides stay ambient SDK concerns — see table at the end). A key seeded after boot stays invisible until restart.

## Every key

Unknown keys are ignored. The credential and the two store endpoints have no safe default — absence stops the boot.

| Key | What it controls | Default | Bad value behavior |
|-----|------------------|---------|--------------------|
| `ENV_TYPE` | plane selection | `dev` | **boot fails** |
| `PORT` | listen port | 8091 | **boot fails** outside 1–65535 |
| `DRAIN_TIMEOUT` | graceful drain on SIGTERM | 10s | falls back to default |
| `MONGO_URI` | MongoDB connection string | — | **boot fails** unless `mongodb://` or `mongodb+srv://` |
| `MONGO_DATABASE` | database name | `chat_db` | falls back to default |
| `MONGO_MAX_POOL_SIZE` | Mongo pool ceiling per instance | 10 | **boot fails** on non-positive/non-integer, or below `MONGO_MIN_POOL_SIZE` |
| `MONGO_MIN_POOL_SIZE` | Mongo connections kept warm | 2 | **boot fails** on non-positive/non-integer, or above `MONGO_MAX_POOL_SIZE` |
| `MONGO_MAX_CONN_IDLE_TIME` | idle Mongo connection lifetime | 30m | **boot fails** unless positive duration |
| `MONGO_CONNECT_TIMEOUT` | Mongo dial timeout | 5s | **boot fails** unless positive duration |
| `MONGO_SERVER_SELECTION_TIMEOUT` | Mongo server-selection timeout | 5s | **boot fails** unless positive duration; `LOCK_TTL` is measured against it |
| `REDIS_ENDPOINT` | Redis address | — | **boot fails** unless `redis://` or `rediss://`; `rediss://` needs no token |
| `REDIS_POOL_SIZE` | Redis pool size per node (cluster) | 10 | **boot fails** on non-positive/non-integer, or below `REDIS_MIN_IDLE_CONNS` |
| `REDIS_MIN_IDLE_CONNS` | Redis connections kept warm | 2 | **boot fails** on non-positive/non-integer, or above `REDIS_POOL_SIZE` |
| `REDIS_CONN_MAX_IDLE_TIME` | idle Redis connection lifetime | 30m | **boot fails** unless positive duration |
| `REDIS_POOL_TIMEOUT` | wait for a free Redis connection | 4s | **boot fails** unless positive duration |
| `REDIS_DIAL_TIMEOUT` | Redis dial timeout | 5s | **boot fails** unless positive duration |
| `REDIS_READ_TIMEOUT` | Redis socket read timeout | 3s | **boot fails** unless positive duration |
| `REDIS_WRITE_TIMEOUT` | Redis socket write timeout | 3s | **boot fails** unless positive duration |
| `API_KEY` | service credential on every RPC | — | **boot fails** unless trimmed value ≥ 16 chars |
| `RATE_LIMIT_READ_MAX` | shared `GetChat`+`ListChats`+`GetChatHistory` budget/min | 600 | **boot fails** on ≤0 or non-integer |
| `RATE_LIMIT_CREATE_MAX` | `CreateChat` budget/min | 10 | **boot fails** on ≤0 or non-integer |
| `RATE_LIMIT_WRITE_MAX` | shared `RenameChat`+`DeleteChat`+`SaveUserMessage`+`SaveAnalysisMessage` budget/min | 60 | **boot fails** on ≤0 or non-integer |
| `LOCK_TTL` | cache-fill lock lifetime | 10s | **boot fails** unless positive and > `MONGO_SERVER_SELECTION_TIMEOUT` + 1s slack |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | observability gate | unset → nothing emitted | set without a ≥16-char license key → **boot fails** |
| `NEW_RELIC_LICENSE_KEY` | ingest key, sent as `api-key` header | unset | demanded only when the endpoint is set |
| `OTEL_SERVICE_NAME` | resource name on all signals | `chats` | falls back to default |
| `OTEL_SERVICE_VERSION` | resource version | `dev` | falls back to default |
| `OTEL_TRACE_SAMPLE_RATIO` | trace sample fraction, `(0, 1]` | 1.0 | **boot fails** (NaN rejected) |
| `LOG_LEVEL` | Zap level for all log sinks: `debug`, `info`, `warn`, or `error` (case-insensitive) | `info` | **boot fails** on any other value |

Fail-fast: `PORT`, `API_KEY`, `MONGO_URI`, `REDIS_ENDPOINT`, the three rate limits, the Mongo/Redis pool tunables, `LOCK_TTL`, the OTel gate/ratio, and `LOG_LEVEL`. Absent or blank pool counts fall back to their defaults above; a present-but-invalid pool value fails. Fallback-to-default: `DRAIN_TIMEOUT`, `MONGO_DATABASE`, `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`. An unreachable Redis endpoint does **not** fail the boot — [Cache](../concepts/cache.md).

## How a boot resolves

```mermaid
graph TB
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev (default)"| DEV["dev plane:<br/>process env wins over infra/environments/.env"]
    FLICK -->|"prod"| PROD["prod plane:<br/>secrets blob + SSM tree, fetched once"]
    FLICK -->|"anything else"| DIE["boot fails: unknown flick"]
    DEV --> RESOLVE{"Resolve field by field"}
    PROD --> RESOLVE
    RESOLVE -->|"bad port, short credential, malformed URI,<br/>bad rate limit / LOCK_TTL / ratio"| FAIL["boot fails fast:<br/>named ConfigError"]
    RESOLVE -->|"malformed DRAIN_TIMEOUT,<br/>blank database or service name"| DEF["safe default wins"]
    RESOLVE -->|"every value legal"| READY["frozen for the<br/>process lifetime"]
    DIE --> END(["end"])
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
    note for SecretsManagerAdapter "one GetSecretValue on detectai/chats/secrets - a JSON object of string values"
    note for ParameterStoreAdapter "paged GetParametersByPath under /detectai/chats/ - plain String only, SecureString refused"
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
        +MongoURI: string
        +MongoDatabase: string
        +MongoMaxPoolSize: int
        +MongoMinPoolSize: int
        +MongoMaxConnIdleTime: Duration
        +MongoConnectTimeout: Duration
        +MongoServerSelectionTimeout: Duration
        +RedisEndpoint: string
        +RedisPoolSize: int
        +RedisMinIdleConns: int
        +RedisConnMaxIdleTime: Duration
        +RedisPoolTimeout: Duration
        +RedisDialTimeout: Duration
        +RedisReadTimeout: Duration
        +RedisWriteTimeout: Duration
        +APIKey: string
        +LockTTL: Duration
        +RateLimitReadMax: int
        +RateLimitCreateMax: int
        +RateLimitWriteMax: int
        +OTelEndpoint: string
        +NewRelicKey: string
        +OTelName: string
        +OTelVersion: string
        +OTelSampleRatio: float64
        +LogLevel: string
    }
    class ConfigError {
        -cause: error
        +Error()
        +Unwrap()
    }
    Resolve ..> Config : field by field
    Resolve ..> ConfigError : the flick, the factory and Resolve wrap here - nowhere else
    note for Config "defaults - 8091, 10s drain, chat_db, 600/10/60 rate budgets, chats, dev, ratio 1"
    note for Config "the observability gate lives in OTelEndpoint alone - blank disables, set demands NewRelicKey"
    note for ConfigError "errors.Is reaches the cause through Unwrap - the boot logs one typed error and exits"
```

## Bootstrap variables (not Config fields)

Consumed by the AWS SDK / factories, never by `Resolve`. They ship in the template so `make run` sourcing and compose `env_file` carry them:

| Key | Role |
|-----|------|
| `AWS_REGION` | region every AWS client is built against; missing/empty fails the prod boot in the factory |
| `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` / `AWS_SESSION_TOKEN` | credential trio, SDK default chain |
| `AWS_ENDPOINT_URL_SECRETS_MANAGER` / `AWS_ENDPOINT_URL_SSM` | SDK endpoint overrides — point at floci (`host.docker.internal:4566`) locally; unset → region default |

`SECRET_RECOVERY_WINDOW` also ships in the template (commented). `Resolve` never reads it — Orbit's seeder validation does (`TF_VAR_secret_recovery_window`).

## See also

- [Secrets](../guides/secrets.md) · [Quick Start](quickstart.md)
