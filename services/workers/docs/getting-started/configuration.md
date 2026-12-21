# Configuration

Resolved once at boot from one plane, then frozen. A config change needs a restart (service) or a new cold start (Lambda).

## The plane flick

`ENV_TYPE` selects the plane:

| `ENV_TYPE` | Plane |
|------------|-------|
| `dev` (default when unset) | developer plane (below) |
| `prod` | AWS plane (below) |
| anything else | **boot fails** |

## Developer plane (dev)

`DevSource` merges two sources, **process environment winning** over the file:

- File: `infra/environments/.env`, relative to the working directory the process starts in (run from `services/workers/`). Created by `make env` from the committed template; compose feeds the same file to containers via `env_file`. There is no override env var for the path — boot always passes the default (`filepath.Join("infra", "environments", ".env")` in `internal/config/adapters/dotenv.go`).
- Process environment — so containers and test runs can supply everything with no file.

A missing default file is an empty plane (values must then come from the environment); a malformed line fails the boot; an explicitly named missing file also fails (only tests use that path). Blank `KEY=` entries are dropped; last assignment wins. The file is parsed in memory once — nothing writes `os.environ`.

Note the split: `make run` also sources the file into the shell (and repaints three URLs to `localhost`), so under `make run` process env and file agree; a bare `go run` relies on the code path alone.

Telemetry in dev: the template sets `OTEL_EXPORTER_OTLP_ENDPOINT=https://otlp.eu01.nr-data.net` with a dummy license key, so `make env` boots **wired** OTel (exports fail silently batch-wise; nothing fails ingestion). Comment the endpoint out (or blank it) to run dark — [Observability](../concepts/observability.md).

## Prod plane (prod)

`ProdSource` fetches two disjoint AWS sources once at boot; process env and dotenv never reach it:

- **Secrets Manager** — JSON blob `detectai/workers/secrets` (`USERS_API_KEY`, `NEW_RELIC_LICENSE_KEY`)
- **SSM** — plain `String` parameters under `/detectai/workers/` (see [Secrets](../guides/secrets.md) for the key split, declared in repo-root `orbit.yaml`, component `workers-secrets`)

A key present in **both** sources fails the boot. `AWS_REGION` is the one bootstrap variable the prod factory demands (it builds the AWS clients; it is never a `Config` field, and credentials/endpoint overrides stay ambient SDK concerns — see table at the end). CLI credentials chain stays ambient. A key seeded after boot stays invisible until restart. In Lambda this all happens once at cold start (`newCore`); a boot failure makes every invocation return the error (`failedHandler`).

## Every key

Unknown keys are ignored. `USERS_BASE_URL`, `USERS_API_KEY`, and `PAYMENTS_QUEUE_URL` have no safe default — absence stops the boot in every plane.

| Key | What it controls | Default | Bad value behavior |
|-----|------------------|---------|--------------------|
| `ENV_TYPE` | plane selection | `dev` | **boot fails** |
| `PORT` | probe listen port (service mode) | 8096 | **boot fails** outside 1–65535 |
| `DRAIN_TIMEOUT` | graceful HTTP drain on SIGINT/SIGTERM | 5s | **boot fails** on malformed or ≤0 |
| `USERS_BASE_URL` | users service base URL | — | **boot fails** unless http(s) URL |
| `USERS_API_KEY` | `x-api-key` on every ingest call; must equal users `API_KEY` | — | **boot fails** unless trimmed value ≥ 16 chars |
| `PADDLE_ENVIRONMENT` | environment stamped on every ingest request | `sandbox` | blank keeps default; anything else but `sandbox`/`production` → **boot fails**. Not seeded by `workers-secrets` in `orbit.yaml`, so the prod plane always resolves `sandbox` today — see [Secrets](../guides/secrets.md) |
| `PAYMENTS_QUEUE_URL` | queue the dev poller long-polls (mandatory even in Lambda, where it is unused) | — | **boot fails** unless http(s) URL |
| `PAYMENTS_QUEUE_ARN` | Lambda routing key (registry lookup per batch) | unset | never validated; blank → registry holds no route → every Lambda batch returns all records as failures |
| `AWS_ENDPOINT_URL_SQS` | SQS endpoint override (local emulator) | unset → region default | **boot fails** unless http(s) URL |
| `POLL_WAIT` | long-poll wait per receive | 20s | **boot fails** on malformed/≤0, and above 20s (the SQS ceiling) |
| `POLL_BATCH_SIZE` | max messages per receive | 10 | malformed or outside 1–10 → **silently falls back to 10** |
| `INGEST_TIMEOUT` | per-message deadline around `Handle` | 30s | **boot fails** on malformed or ≤0 |
| `LOG_LEVEL` | zap log level (`debug`, `info`, `warn`, `error`) | `info` | blank keeps default; anything else → **boot fails** |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | observability gate | unset → nothing emitted | set without a ≥16-char license key → **boot fails** |
| `NEW_RELIC_LICENSE_KEY` | ingest key, sent as `api-key` header | unset | demanded only when the endpoint is set |
| `OTEL_SERVICE_NAME` | resource name on all signals | `workers` | falls back to default |
| `OTEL_SERVICE_VERSION` | resource version | `dev` | falls back to default |
| `OTEL_TRACE_SAMPLE_RATIO` | trace sample fraction, `(0, 1]` | 1.0 | **boot fails** (NaN rejected) |

Fail-fast: `PORT`, `DRAIN_TIMEOUT`, `USERS_BASE_URL`, `USERS_API_KEY`, `PADDLE_ENVIRONMENT`, `PAYMENTS_QUEUE_URL`, `AWS_ENDPOINT_URL_SQS` (when set), `POLL_WAIT`, `INGEST_TIMEOUT`, `LOG_LEVEL` (when set to a non-blank value), and the OTel gate/ratio. Fallback-to-default: `POLL_BATCH_SIZE` (any invalid input), `OTEL_SERVICE_NAME`, `OTEL_SERVICE_VERSION`, blank `PADDLE_ENVIRONMENT`, blank `LOG_LEVEL`.

URL normalization: `USERS_BASE_URL`, `PAYMENTS_QUEUE_URL`, `AWS_ENDPOINT_URL_SQS` are parsed as http(s), host required, trailing `/` trimmed.

## How a boot resolves

```mermaid
graph TB
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev (default)"| DEV["dev plane:<br/>process env wins over infra/environments/.env"]
    FLICK -->|"prod"| PROD["prod plane:<br/>secrets blob + SSM tree, fetched once"]
    FLICK -->|"anything else"| DIE["boot fails: unknown flick"]
    DEV --> RESOLVE{"Resolve field by field"}
    PROD --> RESOLVE
    RESOLVE -->|"bad port, short credential, malformed URL,<br/>malformed duration, POLL_WAIT > 20s,<br/>bad environment / ratio / OTel gate"| FAIL["boot fails fast:<br/>named ConfigError"]
    RESOLVE -->|"invalid POLL_BATCH_SIZE,<br/>blank service name/version"| DEF["safe default wins"]
    RESOLVE -->|"every value legal"| READY["frozen for the<br/>process lifetime"]
    DIE --> END(["end"])
    FAIL --> END
    DEF --> READY
    READY --> END
```

## Config shapes

`Load`, `DeploymentFlick`, `Resolve` are package-level functions; the factory is a type.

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
    note for SecretsManagerAdapter "one GetSecretValue on detectai/workers/secrets - a JSON object of string values, non-strings refused"
    note for ParameterStoreAdapter "paged GetParametersByPath under /detectai/workers/ - plain String only, SecureString refused"
    note for DotEnvAdapter "default path infra/environments/.env - missing default is an empty plane, malformed fails"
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
        +UsersBaseURL: string
        +UsersAPIKey: string
        +PaddleEnvironment: string
        +PaymentsQueueURL: string
        +PaymentsQueueARN: string
        +SQSEndpoint: string
        +PollWait: Duration
        +PollBatchSize: int
        +IngestTimeout: Duration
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
    note for Config "defaults - 8096, 5s drain, sandbox, 20s poll wait, batch 10, 30s ingest, workers, dev, ratio 1"
    note for Config "the observability gate lives in OTelEndpoint alone - blank disables, set demands NewRelicKey"
    note for ConfigError "errors.Is reaches the cause through Unwrap - the boot logs one typed error and exits"
```

## Bootstrap variables (not Config fields)

Consumed by the AWS SDK / factories, never by `Resolve`. They ship in the template so `make run` sourcing and compose `env_file` carry them:

| Key | Role |
|-----|------|
| `AWS_REGION` | region every AWS client is built against; missing/empty fails the prod boot in the factory (the SDK default chain applies in dev service mode) |
| `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` / `AWS_SESSION_TOKEN` | credential trio, SDK default chain |
| `AWS_ENDPOINT_URL_SECRETS_MANAGER` / `AWS_ENDPOINT_URL_SSM` | SDK endpoint overrides — point at floci (`host.docker.internal:4566`) locally; unset → region default. Note `make run` does **not** repaint these two to `localhost`; only `AWS_ENDPOINT_URL_SQS` is repainted |

`SECRET_RECOVERY_WINDOW` also ships in the template (commented). `Resolve` never reads it — Orbit's seeder validation does (`TF_VAR_secret_recovery_window`).

## See also

- [Secrets](../guides/secrets.md) · [Quick Start](quickstart.md)
