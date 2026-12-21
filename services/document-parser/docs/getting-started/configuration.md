# Configuration

Resolved once at boot from one config plane, frozen in `app.state`. No request re-reads config; a seeded change needs a restart.

## Plane flick: `ENV_TYPE`

Read only from the process environment — never from a file or AWS (`deployment_flick()` in `app/config/settings.py`).

| `ENV_TYPE` (trimmed, lowercased) | Plane |
|---|---|
| `prod` | Prod (AWS) |
| anything else, incl. unset | Dev |

## Dev plane

`DevConfig` merges `{**file, **process_env}` — process env wins.

File resolution (`DotEnvAdapter` in `app/config/adapters/dotenv.py`):

1. Explicit path argument, else `DOTENV_PATH` env var (blank = unset).
2. Else default: `<service root>/infra/environments/.env`, anchored to the package — never the working directory. `make env` creates it from `infra/environments/.env.example`; Docker compose passes the same file as container env, and Orbit seeds prod from it.

Missing default file → empty plane (logged, boot continues). Missing/unreadable explicit path → `DotEnvError`, boot fails.

## Prod plane

`ProdConfig` fetches two disjoint AWS sources once, at adapter construction (`app/config/provider.py`):

- Secrets Manager (`detectai/document-parser/secrets`): one JSON blob, env-named keys — secrets (`API_KEY`, `NEW_RELIC_LICENSE_KEY`).
- SSM parameters (`/detectai/document-parser/`): plain `String` parameters only; a `SecureString` there fails the boot.

Clients use `AWS_REGION` from the process env and boto3's default credential chain. No endpoint knob; relocation is via boto3's native `AWS_ENDPOINT_URL_*` vars. A key present on both planes (case-insensitive) fails the boot naming the duplicates. Seeding: [Infrastructure](../guides/infrastructure.md).

## Every key

`Settings` fields are the env keys, uppercased (`Settings.from_provider` reads each field name uppercased; unknown keys ignored). Last three rows are not `Settings` fields.

| Key | Controls | Default | Bad value |
|-----|----------|---------|-----------|
| `API_KEY` | credential checked against `x-api-key` | — | **boot fails** unless ≥ 16 chars |
| `ENV_TYPE` | plane flick (above) | `dev` | not `prod` → dev |
| `UPLOAD_LIMIT_BYTES` | transport body bound | 3 MiB (3,145,728) | falls back to default |
| `MAX_PDF_PAGES` | PDF admission bound | 1,000 | falls back to default |
| `DOCX_MAX_UNCOMPRESSED_BYTES` | DOCX unpack bound | 30 MiB (31,457,280) | falls back to default |
| `PROCESSING_BUDGET_SECONDS` | extraction deadline | 10 | falls back to default |
| `OUTPUT_CHAR_LIMIT` | output cap before truncation | 1,000,000 | falls back to default |
| `HEADER_REPETITION_RATIO` | rule (a) page share | 0.8 | **boot fails** outside (0, 1) |
| `REPETITION_MIN_PAGES` | rule (a) minimum pages | 4 | **boot fails** if < 2 |
| `HEADER_EDGE_ZONE_RATIO` | rule (a) edge band | 0.20 | **boot fails** outside (0, 0.5) |
| `EDGE_ZONE_RATIO` | rule (b) edge band | 0.10 | **boot fails** outside (0, 0.5) |
| `EDGE_TOLERANCE_RATIO` | rule (a) vertical drift | 0.02 | **boot fails** outside (0, 1) |
| `FOLIO_MONOTONIC_RATIO` | rule (b) monotonic share | 0.70 | **boot fails** outside (0, 1) |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | observability gate | unset (= disabled) | blank = unset |
| `NEW_RELIC_LICENSE_KEY` | OTLP ingest key | unset | **boot fails** if endpoint set and key < 16 chars |
| `OTEL_SERVICE_NAME` | resource `service.name` | `document-parser` | — |
| `OTEL_SERVICE_VERSION` | resource `service.version` | unset → `dev` | — |
| `OTEL_TRACE_SAMPLE_RATIO` | trace sampling | 1.0 | **boot fails** outside (0, 1] |
| `LOG_LEVEL` | base log level for every sink: `debug`, `info`, `warn`, `error`, `critical` | `info` | **boot fails** on an unknown value; blank = `info` |
| `AWS_REGION` | prod plane only: boto3 region | — | **boot fails** on prod if unset |
| `PORT` | compose host port (not read by the app) | 8000 | compose-only |
| `DOTENV_PATH` | dev file path override (not a `Settings` field) | `infra/environments/.env` | explicit missing file fails boot |
| `SECRET_RECOVERY_WINDOW` | Orbit seeding only, real-AWS plane: 0 or 7–30 days | 30 | emulator plane ignores it (forced 0) |

Numeric bounds and budget fail closed: unreadable or non-positive → default, boot continues. `API_KEY`, cleaning knobs, sample ratio, `LOG_LEVEL`, and the OTel gate fail the boot.

## Boot resolution

```mermaid
graph TB
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"prod"| PROD["prod plane:<br/>Secrets Manager blob + SSM parameters"]
    FLICK -->|"anything else"| DEV["dev plane:<br/>process env wins over the dev file"]
    DEV --> VALIDATE["Settings validation,<br/>once, at boot"]
    PROD --> VALIDATE
    VALIDATE --> CRED{"credential missing,<br/>or a cleaning knob<br/>out of range?"}
    CRED -->|"yes"| DIE["boot fails fast:<br/>named error, nothing served"] --> END(["end"])
    CRED -->|"no"| BOUNDS{"numeric bound<br/>unreadable?"}
    BOUNDS -->|"yes"| SAFE["fail closed:<br/>the safe default wins"] --> READY["settings locked for the<br/>process lifetime"] --> END
    BOUNDS -->|"no"| READY
```

## Components

```mermaid
classDiagram
    class ConfigFactory {
        +create(env_type) ConfigProvider
    }
    class ConfigProvider {
        <<protocol>>
        +get(key, default)
    }
    class DevConfig
    class ProdConfig
    class Settings {
        +from_provider(provider) Settings
    }
    ConfigProvider <|-- DevConfig
    ConfigProvider <|-- ProdConfig
    ConfigFactory ..> DevConfig : ENV_TYPE = dev
    ConfigFactory ..> ProdConfig : ENV_TYPE = prod
    Settings ..> ConfigProvider : consumes once
    note for DevConfig "process env wins over the dev file"
    note for ProdConfig "one Secrets Manager fetch + one SSM fetch, disjoint by contract"
```

Adapters fetch once at construction and cache; planes never refetch. AWS clients are injected (`AWSClientFactory` reads `AWS_REGION`); tests use fakes, so the dev plane imports no boto3.

```mermaid
classDiagram
    class ConfigProvider {
        <<protocol>>
        +get(key, default)
    }
    class _DictConfig {
        -plane
        -values: dict
        +get(key, default)
    }
    class DevConfig
    class ProdConfig
    class DotEnvAdapter {
        -path
        -values: dict
        +fetch()
        +get(key, default)
    }
    class SecretsManagerAdapter {
        -client
        -secret_name
        -values: dict
        +fetch()
        +get(key, default)
    }
    class ParameterStoreAdapter {
        -client
        -ssm_prefix
        -values: dict
        +fetch()
        +get(key, default)
    }
    class AWSClientFactory {
        -region
        +from_env()$
        +create_client(service)
    }
    ConfigProvider <|-- _DictConfig
    _DictConfig <|-- DevConfig
    _DictConfig <|-- ProdConfig
    DevConfig ..> DotEnvAdapter : fetches once
    ProdConfig ..> SecretsManagerAdapter : fetches once
    ProdConfig ..> ParameterStoreAdapter : fetches once
    ConfigFactory ..> AWSClientFactory : prod boot, client plumbing
    note for DevConfig "process environment wins over the dev file"
    note for ProdConfig "refuses the boot when a key is seeded on both planes"
    note for DotEnvAdapter "missing default file is an empty plane; a missing explicit DOTENV_PATH is loud"
    note for SecretsManagerAdapter "one JSON blob fetch; env-named keys"
    note for ParameterStoreAdapter "one paginated path fetch; plain String entries only — SecureString is an error"
    note for AWSClientFactory "region from AWS_REGION; clients injected, never global"
```

`Settings` has 18 fields — the table rows down to `LOG_LEVEL`. Bounds/budget coerce via before-validators (fail closed); cleaning knobs and sample ratio validate ranges; `LOG_LEVEL` normalizes its name (`warn` → `warning`, blank → `info`); the OTel gate is a model-level check.

```mermaid
classDiagram
    class Settings {
        +api_key: str
        +upload_limit_bytes: int
        +max_pdf_pages: int
        +docx_max_uncompressed_bytes: int
        +processing_budget_seconds: float
        +output_char_limit: int
        +header_repetition_ratio: float
        +repetition_min_pages: int
        +header_edge_zone_ratio: float
        +edge_zone_ratio: float
        +edge_tolerance_ratio: float
        +folio_monotonic_ratio: float
        +otel_exporter_otlp_endpoint: str
        +new_relic_license_key: str
        +otel_service_name: str
        +otel_service_version: str
        +otel_trace_sample_ratio: float
        +log_level: str
        +from_provider(provider)$ Settings
    }
    note for Settings "a blank endpoint counts as unset: the OTel gate lives in this field alone"
```

## Errors

```mermaid
classDiagram
    class ConfigError {
        <<RuntimeError>>
    }
    class DotEnvError
    class ConfigFetchError
    ConfigError <|-- DotEnvError
    ConfigError <|-- ConfigFetchError
    note for ConfigError "the base: this service never serves a half-configured boot"
    note for DotEnvError "a requested DOTENV_PATH is missing or unreadable (the absent default is fine)"
    note for ConfigFetchError "AWS_REGION missing, a failed secrets or SSM fetch, a SecureString under the SSM prefix, a non-JSON blob"
```

| Error | Raised when |
|-------|-------------|
| `DotEnvError` | explicit `DOTENV_PATH` file missing or unreadable |
| `ConfigFetchError` | `AWS_REGION` missing on prod, failed Secrets Manager/SSM fetch, `SecureString` under the SSM prefix, non-JSON or binary secret blob |
| `ConfigError` (direct) | same key seeded on both prod planes |

Next: [Secrets](../guides/secrets.md) · [Quick Start](quickstart.md).
