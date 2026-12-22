# Configuration

Resolved **once at boot** from one plane, then frozen. No request re-reads config; a change needs a restart.

## Plane flick

`ENV_TYPE` (read from the process environment only, before any plane loads):

| `ENV_TYPE` | Plane |
|------------|-------|
| `dev` (default when unset) | developer plane |
| `prod` | AWS plane |
| anything else | boot fails |

## Developer plane

Merges two sources, process environment winning:

1. **`infra/environments/.env`** — created by `make env` from the committed template. Path is relative to the working directory: run from `services/payment-webhook/`. No env var overrides the path. Missing file at the default path = empty plane (values come from the environment); malformed file = boot fails naming the line. Blank `KEY=` entries in the file are dropped.
2. **Process environment** — so a container (compose `env_file`) or a test needs no file at all. Note `make run` sources the file into the shell first, so on that path env and file already agree; a direct `go run ./cmd/api` relies on the file read (with container-shaped `host.docker.internal` values from the template — see [Quick Start](quickstart.md)).

The file is parsed in memory; nothing writes `os.Environ`.

## Prod plane

`ProdSource` fetches two disjoint AWS sources once at boot, secrets first:

- **Secrets Manager** — JSON blob `detectai/payment-webhook/secrets` (string values only): `PADDLE_WEBHOOK_SECRET`, `NEW_RELIC_LICENSE_KEY`.
- **SSM parameters** — plain `String` parameters under `/detectai/payment-webhook/` (recursive, paged, prefix stripped; a `SecureString` there fails the boot).

Process env never reaches this plane (except bootstrap vars below). A key present in **both** sources (case-insensitive) fails the boot. Seeding after boot is invisible until restart. Seeding is Orbit's job — see [Secrets](../guides/secrets.md).

## Every key

| Key | Controls | Default | Bad value |
|-----|----------|---------|-----------|
| `ENV_TYPE` | plane flick | `dev` | **boot fails** |
| `PORT` | listen port | 8080 | **boot fails** outside 1–65535 |
| `PADDLE_WEBHOOK_SECRET` | signing credential | — | **boot fails** unless ≥ 16 chars |
| `QUEUE_URL` | SQS queue URL (http/https, path `…/<account>/<queue>`) | — | **boot fails** |
| `MAX_BODY_BYTES` | raw body bound | 1048576 (1 MiB) | falls back to default |
| `PUBLISH_BUDGET` | enqueue budget | 5 s | falls back to default |
| `DRAIN_TIMEOUT` | SIGTERM drain | 10 s | falls back, then clamps up to ≥ budget + 5 s |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | observability gate | unset → nothing emitted | set without a valid license key → **boot fails** |
| `NEW_RELIC_LICENSE_KEY` | OTLP ingest key | unset | demanded (≥ 16 chars) only when endpoint set |
| `OTEL_SERVICE_NAME` | resource `service.name` | `payment-webhook` | blank → default |
| `OTEL_SERVICE_VERSION` | resource `service.version` | `dev` | blank → default |
| `OTEL_TRACE_SAMPLE_RATIO` | trace sampling, (0, 1] | 1.0 | **boot fails** (NaN included) |
| `LOG_LEVEL` | Zap level for all log sinks: `debug`, `info`, `warn`, or `error` (case-insensitive) | `info` | **boot fails** on any other value |

Unknown keys are ignored. Split: numeric bounds and identity fields fail closed to defaults; credential, queue URL, port, and sample ratio fail the boot. The router further clamps the effective body bound to `min(MAX_BODY_BYTES, 256 KiB)`.

## How a boot resolves

```mermaid
graph TB
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev (default)"| DEV["dev plane:<br/>process env wins over infra/environments/.env"]
    FLICK -->|"prod"| PROD["prod plane:<br/>secrets blob + SSM tree, fetched once"]
    FLICK -->|"anything else"| DIE["boot fails: unknown flick"]
    DEV --> RESOLVE{"Resolve field by field"}
    PROD --> RESOLVE
    RESOLVE -->|"credential blank or short,<br/>port out of range, queue URL<br/>malformed, ratio outside (0, 1]"| FAIL["boot fails fast:<br/>named error"]
    RESOLVE -->|"a numeric bound unreadable"| SAFE["fail closed:<br/>the safe default wins"]
    RESOLVE -->|"every value legal"| READY["frozen for the<br/>process lifetime"]
    DIE --> END(["end"])
    FAIL --> END
    SAFE --> END
    READY --> END
```

## Config shapes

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
    note for ConfigFactory "dev builds DotEnv and DevSource - prod goes through the AWSClientFactory pair, with the secrets read happening before any SSM work"
    note for Resolve "absence is a normal result on Source - Get never errors, parsing owns the verdict per field"
```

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
    note for ProdSource "one fetch per plane at boot - keys seeded on both planes fail the boot, and an env stray cannot leak in"
    note for SecretsManagerAdapter "one GetSecretValue on detectai/payment-webhook/secrets - a JSON blob of env-named keys, string values only"
    note for ParameterStoreAdapter "paged GetParametersByPath under /detectai/payment-webhook/ - prefix-stripped, plain String entries only"
    note for AWSClientFactory "the region resolves once through the SDK default chain - credentials stay ambient, never config fields"
```

```mermaid
classDiagram
    class Config {
        +Port: int
        +DrainTimeout: Duration
        +PaddleSecret: string
        +MaxBodyBytes: int64
        +QueueURL: string
        +PublishBudget: Duration
        +OTelEndpoint: string
        +NewRelicKey: string
        +OTelName: string
        +OTelVersion: string
        +OTelSampleRatio: float64
        +LogLevel: string
    }
    note for Config "defaults - 8080, 10 s drain clamped over the budget, 1 MiB bound, 5 s budget, payment-webhook, dev, ratio 1"
    note for Config "the observability gate lives in OTelEndpoint alone - blank is a disabled boot, a set endpoint demands NewRelicKey at the credential floor"
```

```mermaid
classDiagram
    class Load {
        <<function>>
    }
    class ConfigError {
        -cause: error
        +Error()
        +Unwrap()
    }
    Load ..> ConfigError : the flick, the factory, and Resolve wrap here - nowhere else
    note for ConfigError "errors.Is reaches the cause through Unwrap - the boot logs one typed error and exits, nothing half-configured ever serves"
    note for Load "failures name their env key and the fix - the attempted secret is never echoed"
```

## Bootstrap variables (config owns none)

Read once from the process environment by the AWS SDK default chain, never by `Resolve`:

| Key | Role |
|-----|------|
| `AWS_REGION` | region for every AWS client; required on the prod plane (boot fails without it) |
| `AWS_ENDPOINT_URL_SQS` | SQS endpoint override (template: emulator) |
| `AWS_ENDPOINT_URL_SECRETS_MANAGER`, `AWS_ENDPOINT_URL_SSM` | endpoint overrides; template points both at the floci emulator on `host.docker.internal:4566` |
| `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` / `AWS_SESSION_TOKEN` | credential chain (template ships dummy `x`/`x`; session token commented out) |

`infra/environments/.env.example` ships all of the above so `make run` sourcing and compose `env_file` carry them. Override endpoints per-boot by exporting them (process env) or editing your local `.env`. `SECRET_RECOVERY_WINDOW` (commented in the template) is not service config — Orbit's seeding reads it for the AWS-plane secret recovery window (see [Secrets](../guides/secrets.md)).

Compose (`infra/compose/compose.yml`): `env_file: ../environments/.env` injects the whole file (the `make` wrapper passes `--env-file`, falling back to the example when `.env` is missing). The `environment:` block additionally pins `PORT: "8080"`, defaults `QUEUE_URL` and `AWS_ENDPOINT_URL_SQS` to the emulator, and binds the credential trio from interpolation — a shell value wins over the file for those keys.

## Next

- **[Secrets](../guides/secrets.md)** — provisioning the credentials
- **[Quick Start](quickstart.md)** — a working local boot
