# Secrets

Two credentials: `API_KEY` (guards `/extract`) and `NEW_RELIC_LICENSE_KEY` (only when OTLP export is on). Real values live only in gitignored files: `infra/environments/.env`, `infra/environments/.env.load`. Committed: `.env.example`, `.env.load.example`.

## Where each value lives

| Value | Dev | Prod | Load rig |
|-------|-----|------|----------|
| `API_KEY` | process env, else `infra/environments/.env` (default; `DOTENV_PATH` overrides) | Secrets Manager blob, key `API_KEY` | `infra/environments/.env.load` |
| `NEW_RELIC_LICENSE_KEY` | process env or dev file | Secrets Manager blob, key `NEW_RELIC_LICENSE_KEY` | not needed (endpoint unset) |
| `API_URL` | — | — | `infra/environments/.env.load` |

Never log a secret value or extracted document text. The app logs neither.

## Resolution at boot

```mermaid
graph LR
    START(["start: boot"]) --> FLICK{"ENV_TYPE?"}
    FLICK -->|"dev"| DEV["process environment<br/>wins over the dev file"]
    FLICK -->|"prod"| PROD["one Secrets Manager fetch,<br/>JSON blob of env-named keys"]
    DEV --> CHECK{"API_KEY present<br/>and ≥ 16 chars?"}
    PROD --> CHECK
    CHECK -->|"no"| DIE["boot fails:<br/>named config error"] --> END(["end"])
    CHECK -->|"yes"| LOCKED["settings locked for the process;<br/>the value is never logged"]
    LOCKED --> END
```

Read once, frozen for the process lifetime. Rotation = update the plane + restart. See [Configuration](../getting-started/configuration.md).

## Check at runtime

```mermaid
graph LR
    START(["start: extract request"]) --> HDR{"x-api-key<br/>header present?"}
    HDR -->|"no"| WARNW["warning log: 'missing'<br/>(never the value)"] --> AUTH401["401, generic detail"] --> END(["end"])
    HDR -->|"yes"| CMP["constant-time compare<br/>(secrets.compare_digest)<br/>over UTF-8 bytes"]
    CMP -->|"mismatch"| WARNI["warning log: 'invalid'<br/>(never the value)"] --> AUTH401
    CMP -->|"match"| GO["the pipeline continues"] --> END
```

| Rule | Why |
|------|-----|
| `x-api-key` only carrier | one comparison path; no `Authorization: Bearer` |
| `secrets.compare_digest` over UTF-8 bytes | no timing leak; non-ASCII candidate is a mismatch, not a 500 |
| missing ≡ invalid in the response | no oracle for trying variants (the warning log does distinguish) |
| attempts logged without the value | incident shows what happened, not what was typed |
| probes stay open | monitoring needs no secret |

## Provisioning (prod)

Seeded from `infra/environments/.env` via Orbit directly (no make wrapper). From repo-root `tools/orbit/`:

```sh
go run ./cmd/orbit check --plane floci                          # validate .env, preview — no terraform, no AWS
go run ./cmd/orbit plan --plane floci document-parser-secrets   # terraform plan
go run ./cmd/orbit apply --plane floci document-parser-secrets  # apply (auto on emulator, --yes on real AWS)
```

The seeded payload is one JSON object: `{"API_KEY": "…", "NEW_RELIC_LICENSE_KEY": "…"}`. Prod boot reads the whole blob at once; blob and SSM planes must be disjoint — a key on both fails boot. Full flow: [Infrastructure](infrastructure.md).

### Rotation

1. Update the value in its plane (edit dev file / process env, or re-apply the prod blob via Orbit above).
2. Restart. Config resolves once per boot, so the new key goes live when a new instance starts — never mid-flight.

## Hygiene

- Real values only in gitignored files, never in templates.
- `API_KEY` ≥ 16 chars (enforced); make it long anyway.
- Keep your own tooling as quiet as the app: no echoing credentials into logs.
- No second credential carrier.

Next: [Configuration](../getting-started/configuration.md) · [Quick Start](../getting-started/quickstart.md).
