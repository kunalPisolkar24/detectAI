---
name: inference
description: DetectAI's inference — the Python gRPC service that scores text with pinned ONNX models (services/inference). Use when working anywhere in that tree — the gRPC servicer and auth interceptor, the analysis pipeline, preprocessing, engine, or aggregation, model pull, load, or warmup, config planes or secrets tooling, the observability facade or null realization, unit/integration tests or the k6 load rig, or local/docker running. For dashboards and alerts, use the iac-observability skill; for the Orbit driver, use the orbit skill.
---

# Inference

Submitted text enters. A detect verdict exits, unary or streamed. The service holds no database, no queue, and no per-request state between calls. Boot completes config, pull, load, and warmup before the port binds.

## Invariants

- Admission rejects an over-limit submission. Admission never truncates submitted text and never rewrites submitted text. Highlight offsets address the text the client sent.
- A saturated model sheds the request with `RESOURCE_EXHAUSTED`. The service queues no document behind the engine pool.
- Batching slices one document. Cross-request batching does not exist in this service.
- `x-api-key` metadata is the only credential carrier. Health methods pass open. Reflection passes open on the dev plane only.
- Error details expose input faults and capacity faults. Internal faults return one generic detail.
- Config resolves once at boot into `Settings`. A config change requires a restart.
- Enabled models decide the pull set and the load set. The served set in Settings governs both.
- Instrument names and attribute keys in `app/observability/otel/constants.py` are external contracts. Dashboards query the names.
- Every requested execution provider must be effective on the loaded session. A missing provider fails the boot.

## Map

```text
services/inference/
├── app/boot/             assembly, gRPC serving, lifecycle
├── app/handlers/         servicer, wire mapper, auth interceptor
├── app/inference/        analysis, preprocessing, engine, postprocessing
├── app/models/           artifact pull and artifact load
├── app/config/           config planes and typed Settings
├── app/observability/    telemetry seam, adapters, null realization
├── proto/                the inference.v1 contract
├── tests/                unit, integration, load
└── infra/                env templates and compose files
```

## References

| Question | File |
|---|---|
| Where does new code belong? What must boot do? | [architecture](references/architecture.md) |
| How must the gRPC edge accept, refuse, answer, and stream? | [api](references/api.md) |
| How must admission, chunking, scoring, shedding, and aggregation behave? | [pipeline](references/pipeline.md) |
| Why did pull, load, or warmup fail the boot? | [models](references/models.md) |
| Which plane or knob won? Which failures stop the boot? | [config](references/config.md) |
| What do traces, metrics, and logs record? | [observability](references/observability.md) |
| Where do contracts, inputs, constants, errors, and realizations belong? | [conventions](references/conventions.md) |
| Which test suite answers which question? | [testing](references/testing.md) |
| How do local and Docker runs differ? Why did boot refuse? | [running](references/running.md) |

## Guardrails

- Commit templates only. Never commit a real `infra/environments/.env` or `infra/environments/.env.load` value.
- Drive the AWS secrets stack through Orbit only, via the `iac-config` and `orbit` skills. Never run a bare `terraform init` against `iac/config/terraform`.
- Do not share code across services. Do not import another service's package.
- Treat `specification/` as decision history. Cite `specification/`; do not extend `specification/`. Code wins over `specification/` and `docs/` on conflict.
- Never log a secret value. Never log submitted text.
- Do not add a second credential carrier. Do not add `Authorization` handling.
- Do not add a cross-request queue or batching proxy.

## Verification

- Run `make test-cov` and `make typecheck` from `services/inference/` before handoff.
- Run `ruff check` on changed Python files.

## Depth, in canonical docs

| Need | Go to |
|---|---|
| Components and boot wiring | `services/inference/docs/concepts/architecture.md` |
| Gates, both RPCs, draining | `services/inference/docs/concepts/request-flow.md` |
| Admission, cuts, overlap, guards, aggregation | `services/inference/docs/concepts/pipeline.md` |
| Pull, revision check, load, warmup | `services/inference/docs/concepts/models.md` |
| Signals and shutdown | `services/inference/docs/concepts/observability.md` |
| Every env key | `services/inference/docs/getting-started/configuration.md` |
| Contract fields and error codes | `services/inference/docs/reference/rpc-api.md` |
| Every make target | `services/inference/docs/reference/make.md` |
| Load rig manual | `services/inference/tests/load/README.md` |
| Dashboards and alerts | the `iac-observability` skill |
| The secrets driver and manifest | the `orbit` and `iac-config` skills |
