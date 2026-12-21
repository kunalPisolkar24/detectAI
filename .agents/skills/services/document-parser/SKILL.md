---
name: document-parser
description: DetectAI's document-parser — the stateless FastAPI service that turns PDF, DOCX, or TXT uploads into extracted text (services/document-parser). Use when working anywhere in that tree — the HTTP edge, the processing pipeline, code conventions, config planes or secrets tooling, the observability facade, unit/integration tests or the k6 load rig, or local/docker running. For dashboards and alerts, use the iac-observability skill; for the Orbit driver, use the orbit skill.
---

# Document parser

One request enters. Extracted text or a typed refusal exits. The service holds no database, no queue, and no cache between requests.

## Invariants

- Validation returns the sniffed MIME. Downstream code uses only the sniffed MIME. Declared `Content-Type` and filename grant nothing.
- Processing raises typed verdicts. `handlers/extract/verdicts.py` maps verdicts to HTTP. Processing code imports no FastAPI or Starlette type.
- Caps bound the work. The deadline bounds the latency. Neither replaces the other.
- `truncated` is true only when the returned text is incomplete: the output cap cut the text, or a PDF page was skipped unreadable.
- Config resolves once in the lifespan and freezes in `app.state`. A config change requires a restart.
- `x-api-key` is the only credential carrier. Missing and invalid keys return the identical 401 response.
- Instrument names in `observability/otel/constants.py` are external contracts. Dashboards query the names.
- The service implements no 429 response and no 503 shedding.
- Scale means more instances. Do not add a worker pool, an executor, or a queue.

## Map

```text
services/document-parser/
├── app/api/            route declarations only
├── app/handlers/       HTTP translation: bound, delegate, shape
├── app/processing/     admission, then extraction, behind one service
├── app/config/         config planes and typed Settings
├── app/observability/  telemetry facade or NullObservability
├── app/boot/           lifespan and wiring
├── app/middlewares/    API key check and request telemetry
├── tests/              unit, integration, load
└── infra/              env files and compose files
```

## References

| Question | File |
|---|---|
| Where does new code belong? What must boot do? | [architecture](references/architecture.md) |
| How must the HTTP edge accept, refuse, and answer? | [api](references/api.md) |
| How must admission, extraction, the deadline, and the caps behave? | [processing](references/processing.md) |
| Where do constants, contracts, inputs, errors, and DTOs belong? | [conventions](references/conventions.md) |
| How do the dev and prod config planes differ? Which failures stop the boot? | [config](references/config.md) |
| What do traces, metrics, and logs record? What must never fail a request? | [observability](references/observability.md) |
| Which test suite answers which question? | [testing](references/testing.md) |
| How do local and Docker runs differ? Why did boot refuse? | [running](references/running.md) |

## Guardrails

- Commit templates only. Never commit a real `infra/environments/.env` or `infra/environments/.env.load` value.
- Drive the AWS secrets stack through Orbit only. Never run a bare `terraform init` against `iac/config/terraform`.
- Do not share code across services. Do not import another service's package.
- Treat `specification/` as decision history. Cite `specification/`; do not extend `specification/`. Code wins over `specification/` and `docs/` on conflict.
- Never log a secret value. Never log extracted document text.
- Do not add a second credential carrier. Do not add `Authorization: Bearer` handling.

## Verification

- Run `make test` and `make typecheck` from `services/document-parser/` before handoff.
- Run `ruff check` on changed Python files.

## Depth, in canonical docs

| Need | Go to |
|---|---|
| Request flow and boot model | `services/document-parser/docs/concepts/architecture.md` |
| Admission rules | `services/document-parser/docs/concepts/validation.md` |
| Strategies, cleaning, caps | `services/document-parser/docs/concepts/extraction.md` |
| Signals and attribute rules | `services/document-parser/docs/concepts/observability.md` |
| Every env key | `services/document-parser/docs/getting-started/configuration.md` |
| Endpoint and status contract | `services/document-parser/docs/reference/http-api.md` |
| Test design rationale | `services/document-parser/docs/guides/testing.md` |
| Every make target | `services/document-parser/docs/reference/make.md` |
| Dashboards and alerts | the `iac-observability` skill |
| The secrets driver and manifest | the `orbit` and `iac-config` skills |
