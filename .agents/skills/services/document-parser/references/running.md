# Running: local and Docker decisions

Use this file to run the service and to diagnose a refused boot. Run every command from `services/document-parser/`.

## Local loop

- `make install` installs Poetry dependencies.
- `make env` creates `infra/environments/.env` from `infra/environments/.env.example` when the file is missing. `make env` never overwrites an existing file.
- Set a real `API_KEY` of at least 16 characters in `infra/environments/.env` after `make env`. All other keys carry working defaults.
- `make run` starts uvicorn with reload on port 8000 and a 12-second graceful shutdown window.
- Restart after every env edit. Config resolves once per boot.
- An exported environment variable wins over the env file in the dev plane. Test the file value with the variable unset.

## First requests

- `GET /api/v1/health` returns `{"status":"ok"}` with no API key.
- `GET /api/v1/ready` returns `{"status":"ready"}` with no API key.
- `POST /api/v1/extract` with header `x-api-key` and form field `file` returns filename, sniffed `content_type`, `text_length`, `text`, and `truncated`.

## Docker

- `make build` builds image `detectai-document-parser`.
- `make up` runs compose detached and prints `ps`. A shell `PORT` value wins over the env file `PORT` value. Compose maps `${PORT:-8000}` to container port 8000.
- Compose reads `infra/environments/.env` as the service env file. Compose interpolation reads the env file selected in `mk/docker.mk`: `.env` when present, `.env.example` otherwise.
- `make logs` follows the `document-parser` service. `make ps` lists the stack. `make down` stops the stack and removes orphans.
- Local and Docker runs read the same env file. Hot reload is the only local-only behaviour. A config discrepancy between the two runs is an env-file discrepancy until proven otherwise.

## Refused boots

| Boot refusal | Cause | Fix |
|---|---|---|
| `api_key` validation error | `API_KEY` missing or under 16 characters | Set a real value in `infra/environments/.env`; restart |
| Settings validation error on the OTel gate | `OTEL_EXPORTER_OTLP_ENDPOINT` set, license key missing or under 16 characters | Set `NEW_RELIC_LICENSE_KEY`, or unset the endpoint for a null-observability boot |
| `ConfigFetchError` naming `AWS_REGION` | Prod plane selected without `AWS_REGION` in the environment | Set `AWS_REGION`; restart |
| `DotEnvError` naming a path | Explicit dotenv path missing or not a file | Create the file with `make env`, or correct `DOTENV_PATH`; restart |
| `ConfigError` naming overlapping keys | One key seeded in both the secrets blob and SSM | Remove the duplicate seed; re-apply the plane; restart |

## Configuration locations

| Target | File |
|---|---|
| Local app and Docker app | `infra/environments/.env`, from `.env.example` |
| Load rig and e2e rig | `infra/environments/.env.load`, from `.env.load.example` |
| AWS secrets stack | `infra/environments/.env`, consumed by Orbit |

[Back to the briefing](../SKILL.md)
