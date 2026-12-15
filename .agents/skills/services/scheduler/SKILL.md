---
name: scheduler
description: DetectAI's scheduler — the Go service whose maintenance jobs each make one Connect JSON call to the users service, in service (cron + probes) or Lambda (EventBridge) mode (services/scheduler). Use when working anywhere in that tree — the job registry, runner, or users client, the job packages, cron specs or the Lambda handler, config planes or secrets tooling, the OTel facade, unit tests, compose, or local/docker running. For dashboards, alerts, Lambda and schedule provisioning, and the Orbit driver itself, use the iac skill or tools/orbit.
---

# Scheduler

A cron tick or a Lambda event naming one job enters. One Connect JSON call to the users service exits, or a runner-wrapped error exits. The service holds no database, no cache, and no queue of its own. Both entrypoints share one registry, one runner, and one users client.

## Invariants

- One execution is one users RPC. A job builds one request, posts once through the `Poster` seam, and maps the counters its endpoint reports.
- `x-api-key` outbound is the only credential carrier. `USERS_API_KEY` must equal the users service `API_KEY`. Probes take no credential.
- Cron registers a job only when its `*_SPEC` is set. An unset spec leaves the job registered and callable, but never fired by cron. An invalid set spec fails the boot.
- Runtime picks once in `main`: a non-empty `AWS_LAMBDA_RUNTIME_API` selects Lambda, otherwise service mode. One process runs one mode.
- Config resolves once at boot — flick, plane, `Resolve` — and freezes. A config change requires a restart.
- Probes check nothing. A 200 from `/api/v1/health` or `/api/v1/ready` — the path the compose healthcheck calls — proves only that the process serves HTTP.
- `PAYMENT_BATCH_TIMEOUT` must be shorter than `PAYMENT_BATCH_LEASE`, or the boot fails. The sweep's `PADDLE_ENVIRONMENT` must match the users service environment.
- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Dashboards query the names.
- Failures exit at the boundary. Cron logs and discards after the runner records; Lambda returns the error to EventBridge. No app retry loop exists.

## Map

```text
services/scheduler/
├── cmd/scheduler/        dual-runtime entry point (service or Lambda)
├── cmd/healthcheck/      HTTP ready-probe binary for compose
├── internal/app/         boot composition, cron wiring, server lifecycle
├── internal/router/      dev gin engine, probe routes only
├── internal/handlers/    static probe handlers
├── internal/jobs/        registry, contracts, sessions, payments
├── internal/platform/    runner, usersclient, observability
├── internal/config/      typed Config, Resolve, dev/prod planes
├── tests/                unit only
└── infra/                env template and compose file
```

## References

| Question | File |
|---|---|
| Where does new code belong? What must boot, runtime selection, and shutdown do? | [architecture](references/architecture.md) |
| What is the job contract? How is a job added, gated, and bounded per job? | [jobs](references/jobs.md) |
| Where do constants, contracts, inputs, factories, and errors belong? | [conventions](references/conventions.md) |
| Which plane serves a boot? Which failures stop it? What must match the users service? | [config](references/config.md) |
| What do traces, metrics, and logs record? What flushes, and when? | [observability](references/observability.md) |
| Which test suite answers which question? What actually skips? | [testing](references/testing.md) |
| How do service, Lambda, Docker, and probe runs differ? Why did boot refuse? | [running](references/running.md) |

## Guardrails

- Commit templates only. Never commit a real `infra/environments/.env` value.
- Drive the AWS secrets stack through Orbit only, per the `iac` skill. Never run a bare `terraform init` against `iac/config/terraform`.
- Do not share code across services. Do not import another service's package.
- Code wins over the service `README.md` and `docs/` on conflict. This service has a `docs/` tree and no `specification/` tree; invent no specification tree.
- Never log a secret value or the `USERS_API_KEY`.
- Do not add a second credential carrier. Do not add `Authorization: Bearer` handling outbound.
- Do not put HTTP transport, headers, or retries inside a job package. Transport belongs to `usersclient`; retry and dead-letter handling stay outside this service.
- Do not add an HTTP job-trigger endpoint. Scheduled work never enters through the router.
- Do not provision Lambda, EventBridge schedules, or execution roles from this service. Provisioning belongs to IaC; use the `iac` skill.

## Verification

- Run `make vet` and `make test-unit` from `services/scheduler/` before handoff.
- Run `make coverage-check` before handoff. The gate is 95% over unit coverage of `./internal/...`; no Docker is required.

## Depth, in canonical docs

| Need | Go to |
|---|---|
| Service overview, job purposes, planes, runtimes | `services/scheduler/README.md` (code wins where it differs) |
| Job paths, DTOs, registry, runner | code in `services/scheduler/internal/jobs/` and `internal/platform/runner/` |
| Every env key, default, and fail-fast rule | code in `services/scheduler/internal/config/` |
| Wire headers, limits, and the typed error | code in `services/scheduler/internal/platform/usersclient/` |
| Every make target | `services/scheduler/Makefile` and `services/scheduler/mk/` |
| Dashboards, alerts, Lambda and schedule provisioning | the `iac` skill |
| The secrets driver | `tools/orbit`, manifest in repo-root `orbit.yaml` |
