---
name: payment-webhook
description: DetectAI's payment-webhook — the Go/Gin webhook gateway that verifies Paddle-signed deliveries and forwards them verbatim to the payment_events.fifo SQS queue (services/payment-webhook). Use when working anywhere in that tree — the handler, validator, events parser, queue adapter, config planes or secrets tooling, the OTel facade, unit/integration tests or the k6 load rig, compose, or local/docker running. For dashboards and alerts, use the iac-observability skill; for queue provisioning, use the iac-infra skill; for the Orbit driver, use the orbit skill.
---

# Payment-webhook

One delivery enters. A signed, envelope-valid body exits to SQS verbatim, or a typed refusal exits to Paddle. The service holds no database, no cache, and no queue state between requests.

## Invariants

- Gate order is contract: bounded read, signature, envelope, one publish. Oversize answers 413 before auth. Bad signature answers 401 before the envelope.
- The body crosses verbatim. Metadata rides SQS message attributes. The service alters no byte.
- `Paddle-Signature` is the only credential carrier. Every signature failure class returns the identical 401 body.
- Envelope advisories count only. A missing `notification_id` and an unaddressable body never reject a delivery.
- Config resolves once at boot and freezes. A config change requires a restart.
- Probes check nothing. A 200 from `/api/v1/health` or `/api/v1/ready` proves only that the process serves HTTP.
- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Dashboards query the names.
- Scale means more instances. The service adds no worker pool, no app-side dedup store, and no in-process queue.

## Map

```text
services/payment-webhook/
├── cmd/api/              boot entry point
├── cmd/healthcheck/      TCP-dial probe binary for compose and Lambda
├── internal/app/         boot composition and process lifecycle
├── internal/router/      gin engine, routes, read-bound clamp
├── internal/handlers/    paddle ingress face and static probes
├── internal/platform/    validator, events, queue, observability
├── internal/config/      typed Config, Resolve, dev/prod planes
├── tests/                unit, integration, load
└── infra/                env templates and compose files
```

## References

| Question | File |
|---|---|
| Where does new code belong? What must boot and shutdown do? | [architecture](references/architecture.md) |
| Where do constants, sentinels, inputs, interfaces, and factories belong? | [conventions](references/conventions.md) |
| How must the bounded read, signature, and envelope behave? | [validation](references/validation.md) |
| What crosses to SQS? How do dedup, grouping, budget, and faults map? | [delivery](references/delivery.md) |
| Which plane serves a boot? Which failures stop it? | [config](references/config.md) |
| What do traces, metrics, and logs record? | [observability](references/observability.md) |
| Which test suite answers which question? What actually skips? | [testing](references/testing.md) |
| How do local, Docker, and probe runs differ? Why did boot refuse? | [running](references/running.md) |

## Guardrails

- Commit templates only. Never commit a real `infra/environments/.env` or `infra/environments/.env.load` value.
- Never log a secret, a signature value, or a request body.
- Do not add a second credential carrier. Do not add `x-api-key` or `Authorization: Bearer` handling.
- Do not add queue creation, queue attribute lookup, an app retry loop, or an app-side dedup store. Queue provisioning belongs to IaC.
- Drive the AWS secrets stack through Orbit only, per the `iac-config` and `orbit` skills. Never run a bare `terraform init` against `iac/config/terraform`.
- Do not share code across services. Do not import another service's package.
- Treat `specification/` as decision history. Cite `specification/`; do not extend `specification/`. Code wins over `specification/` and `docs/` on conflict.

## Verification

- Run `make vet` and `make test-unit` from `services/payment-webhook/` before handoff.
- Run `make test` only with Docker available. The queue integration suite fails without Docker.
- Run `make coverage-check` only with Docker available. The gate is 95%.

## Depth, in canonical docs

| Need | Go to |
|---|---|
| Module map, boot and shutdown lifecycle | `services/payment-webhook/docs/concepts/architecture.md` |
| Admission order and bounds | `services/payment-webhook/docs/concepts/validation.md` |
| Queue contract and group ladder | `services/payment-webhook/docs/concepts/delivery.md` |
| Every env key and fail-fast rule | `services/payment-webhook/docs/getting-started/configuration.md` |
| Endpoint and status contract | `services/payment-webhook/docs/reference/http-api.md` |
| Every make target | `services/payment-webhook/docs/reference/make.md` |
| Dashboards, alerts, queue provisioning | the `iac-observability` and `iac-infra` skills |
| The secrets driver and manifest | the `orbit` and `iac-config` skills |
