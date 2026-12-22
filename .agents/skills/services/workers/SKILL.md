---
name: workers
description: DetectAI's workers — the Go service whose SQS queue consumers map one message to one downstream users-service call (services/workers). Use when working anywhere in that tree — the consumers and registry, the payments mapping and drop-vs-retry rules, the poller, processor, or usersclient, config planes or secrets tooling, the dual service/Lambda runtime, the OTel facade or its null boot, unit tests, compose, or local/docker running. For dashboards and alerts, use the iac-observability skill; for queue provisioning, use the iac-infra skill; for the Orbit driver, use the orbit skill.
---

# Workers

One SQS message enters. One downstream call on the users service exits — or a deliberate drop, or a failure left queued for redelivery. The service holds no database, no cache, and no business rules of its own.

## Invariants

- One message is one downstream call. The payments consumer makes exactly one `PaymentWorkerService.IngestEvent` attempt per message and discards the `inserted` verdict, so a duplicate still acks.
- Batches run sequentially in delivery order. A failure never stops the batch. Sequential processing preserves per-group FIFO order.
- Only successful messages are deleted. In service mode the poller deletes the successes; in Lambda the mapping deletes everything not returned as a partial batch failure.
- Deliberate drops ack. An unmappable message, or one users rejects as `invalid_argument`, returns nil and is never redelivered. Every other failure propagates and stays queued.
- `x-api-key` is the only outbound credential carrier. The `USERS_API_KEY` value must equal the users service `API_KEY`.
- `PADDLE_ENVIRONMENT` rides every ingest request and must match the users service environment.
- The runtime is selected by `AWS_LAMBDA_RUNTIME_API` alone. Service mode serves probes and long-polls; Lambda mode polls nothing and serves nothing.
- Config resolves once at boot and freezes. A config change requires a restart or a new cold start.
- Probes check nothing. A 200 from `/api/v1/health` or `/api/v1/ready` proves only that the process serves HTTP.
- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Dashboards query the names.

## Map

```text
services/workers/
├── cmd/workers/          entry point, runtime selection
├── cmd/healthcheck/      HTTP ready-probe binary for compose
├── internal/app/         boot composition (both runtimes), server lifecycle
├── internal/router/      gin engine, probe routes only
├── internal/handlers/    static probes
├── internal/consumers/   registry, consumer contracts, payments mapping
├── internal/platform/    queue poller, processor, usersclient, observability
├── internal/config/      typed Config, Resolve, dev/prod planes
├── tests/                unit tests (the only suite)
└── infra/                env templates and compose files
```

## References

| Question | File |
|---|---|
| Where does new code belong? What must boot, runtime selection, and shutdown do? | [architecture](references/architecture.md) |
| What is the consumer contract? Which messages drop, and which retry? | [consumers](references/consumers.md) |
| Where do constants, sentinels, inputs, DTOs, interfaces, and factories belong? | [conventions](references/conventions.md) |
| Which plane serves a boot? Which failures stop it? What must match users? | [config](references/config.md) |
| What do traces, metrics, and logs record? | [observability](references/observability.md) |
| Which test suite answers which question? What actually skips? | [testing](references/testing.md) |
| How do service mode, Lambda mode, local, and Docker runs differ? Why did boot refuse? | [running](references/running.md) |

## Guardrails

- Commit templates only. Never commit a real `infra/environments/.env` value.
- Drive the AWS secrets stack through Orbit only, per the `iac-config` and `orbit` skills. Never run a bare `terraform init` against `iac/config/terraform`.
- Do not share code across services. Do not import another service's package; the users wire shape is hand-written in `internal/platform/usersclient/`.
- Code wins over `README.md` and `docs/` on conflict. This service has a `docs/` tree and no `specification/` tree; invent no specification tree.
- Never log a secret value or a message body. Log message ids, event ids, and verdicts only.
- Do not add a second credential carrier. The outbound carrier is `x-api-key` alone; add no `Authorization: Bearer` handling.
- Do not provision queues, DLQs, Lambda functions, or event source mappings here. Provisioning belongs to IaC. Set no visibility timeout, redrive policy, or dedup setting in this service.
- Do not add a database, a cache, a dedup store, an app-side retry loop, or parallel batch processing. Redelivery is the retry mechanism; sequential order is the FIFO mechanism.

## Verification

- Run `make vet` and `make test-unit` from `services/workers/` before handoff.
- Run `make coverage-check` before handoff. The gate is 95% over `./internal/...`, measured on the unit tree alone.

## Depth, in canonical docs

This service has a `docs/` tree; the service README is its index.

| Need | Go to |
|---|---|
| Consumer inventory, planes, runtimes, adding a worker | `services/workers/docs/concepts/consumers-and-mapping.md` |
| Boot, wiring, and every source-level contract | `services/workers/docs/concepts/architecture.md`, then the code under `services/workers/internal/` |
| Every make target | `services/workers/Makefile` and `services/workers/mk/` |
| Dashboards, alerts, queue provisioning | the `iac-observability` and `iac-infra` skills |
| The secrets driver and manifest | the `orbit` and `iac-config` skills |
