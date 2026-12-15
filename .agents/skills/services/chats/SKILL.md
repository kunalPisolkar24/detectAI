---
name: chats
description: DetectAI's chats — the Go/ConnectRPC chat store over Gin, MongoDB, and Redis (services/chats). Use when working anywhere in that tree — the Connect handler and interceptors, the service use cases, the MongoDB repository or Redis cache plane, config planes or secrets tooling, the OTel facade, unit/integration tests or the k6 load rig, compose, or the proto contract. For dashboards and alerts, use the iac-observability skill; for the Orbit driver, use the orbit skill.
---

# Chats

Eight unary RPCs enter. A chat, a message page, or a typed refusal exits. MongoDB is the source of truth; Redis is a disposable overlay. The service runs no worker pool, no queue, and no streaming RPC.

## Invariants

- Interceptor order is contract: telemetry, timeout, auth, rate limit, handler. Telemetry is outermost, so refusals from the inner interceptors count too.
- Identity rides headers, never the body: `x-api-key` authenticates the caller, `x-user-id` names the owner. Missing and wrong keys return the same `unauthenticated` code.
- Ownership sits in the query and the cache key. A missing chat and another owner's chat return the one `not_found` code, on a cache hit as on a miss.
- Mongo writes first. Redis invalidation follows, best-effort. A cache fault never fails an RPC: reads degrade to Mongo, the limiter fails open.
- Writes replay instead of overwriting. A duplicate user-message id returns the stored message. A terminal analysis state accepts only an identical replay.
- History pages by keyset on `(created_at, _id)` behind an opaque, chat-bound cursor. A malformed or foreign cursor is `invalid_argument`, never a fallback to the first page.
- Config resolves once at boot and freezes. A config change requires a restart.
- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Dashboards query the names.
- `/api/v1/health` proves only that the process serves HTTP. `/api/v1/ready` additionally pings MongoDB within 2s.

## Map

```text
services/chats/
├── cmd/api/              boot entry point
├── cmd/healthcheck/      HTTP ready-probe binary for compose
├── internal/app/         boot composition, HTTP server, drain
├── internal/router/      gin engine, probes, grpchealth, reflection, interceptor wiring
├── internal/handlers/    Connect face, interceptors, probes, error mapping
├── internal/services/    use cases, validation recording, cache-aside orchestration
├── internal/repository/  MongoDB access, keyset cursor, indexes
├── internal/platform/    Mongo client, Redis cache plane, observability
├── internal/config/      typed Config, Resolve, dev/prod planes
├── internal/models/      shared vocabulary: shapes, enums, sentinels, limits, cursor codec
├── proto/                the chats.v1 contract, eight RPCs
├── tests/                unit, integration, load
└── infra/                env templates and compose files
```

## References

| Question | File |
|---|---|
| Where does new code belong? What must boot and shutdown do? | [architecture](references/architecture.md) |
| How must the RPC edge accept, refuse, answer, and replay? | [api](references/api.md) |
| How do Mongo truth, the Redis overlay, cursors, and the analysis machine interact? | [data](references/data.md) |
| Where do constants, sentinels, inputs, interfaces, and factories belong? | [conventions](references/conventions.md) |
| Which plane serves a boot? Which failures stop it? | [config](references/config.md) |
| What do traces, metrics, and logs record? What must never fail a request? | [observability](references/observability.md) |
| Which test suite answers which question? What actually skips? | [testing](references/testing.md) |
| How do local, Docker, and load runs differ? Why did boot refuse? | [running](references/running.md) |

## Guardrails

- Commit templates only. Never commit a real `infra/environments/.env` or `infra/environments/.env.load` value.
- Drive the AWS secrets stack through Orbit only, per the `iac-config` and `orbit` skills. Never run a bare `terraform init` against `iac/config/terraform`.
- Do not share code across services. Do not import another service's package.
- Treat `specification/` as decision history. Cite `specification/`; do not extend `specification/`. Code wins over `specification/` and `docs/` on conflict.
- Never log a secret value, an API key, message content, or a raw owner id. Rate-limit logs carry a short owner hash only.
- Do not add a second credential carrier. Do not add `Authorization: Bearer` handling.
- Redis never fails an RPC. Do not turn a cache fault, a lock fault, or a limiter fault into a Connect error.
- Keep ownership in every chat-scoped query and cache key. Never answer existence from a bare id lookup.
- Add no worker pool, no queue, and no streaming RPC. The request path stays synchronous; scale means more instances.

## Verification

- Run `make vet` and `make test-unit` from `services/chats/` before handoff, and `make test` for the full suite. Integration tests skip without Docker, so a Dockerless green run proves unit paths only.
- Run `make coverage-check` only with Docker available. The gate is 95% over unit plus integration.

## Depth, in canonical docs

| Need | Go to |
|---|---|
| Module map, boot and shutdown lifecycle | `services/chats/docs/concepts/architecture.md` |
| Interceptors, auth, validation, cache read-through | `services/chats/docs/concepts/request-flow.md` |
| Cache keys, TTLs, invalidation, failure semantics | `services/chats/docs/concepts/cache.md` |
| Collections, indexes, keyset cursor, analysis state machine | `services/chats/docs/concepts/data-model.md` |
| OTel gate, instruments, recording sites | `services/chats/docs/concepts/observability.md` |
| Every env key and fail-fast rule | `services/chats/docs/getting-started/configuration.md` |
| RPCs, codes, pagination, rate limits, reflection | `services/chats/docs/reference/rpc-api.md` |
| Every make target | `services/chats/docs/reference/make.md` |
| Secrets placement and Orbit verbs | `services/chats/docs/guides/secrets.md` |
| Dashboards and alerts | the `iac-observability` skill |
| The secrets driver and manifest | the `orbit` and `iac-config` skills |
