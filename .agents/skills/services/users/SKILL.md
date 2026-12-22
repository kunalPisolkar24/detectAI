---
name: users
description: DetectAI's users — the Go/ConnectRPC identity, session, and payment service over Postgres and Redis, fronting pass-through chats and inference facades (services/users). Use when working anywhere in that tree — the Connect handlers and interceptors, the auth, session, usage, or payments use cases, the Postgres repository or Redis cache plane, config planes or secrets tooling, the downstream chats, inference, Paddle, geo, or OAuth clients, the OTel facade, unit/integration tests or the k6 load rig, migrations, compose, or the proto contract. For dashboards and alerts, use the iac-observability skill; for the Orbit driver, use the orbit skill.
---

# Users

Thirty-five RPCs enter. A session, a user, a payment view, a claimed-event outcome, a facade pass-through, or a typed refusal exits. Postgres is the source of truth; Redis is a disposable overlay. Scheduled payment work and session cleanup stay caller-driven RPCs — this service runs no cron, no queue consumer, and no worker pool of its own.

## Invariants

- `x-api-key` authenticates every RPC. Twenty-seven procedures additionally require a live `X-Session-Id`; `AuthService` (3), `PaymentWorkerService` (4), and `UserService.Cleanup` are API-key-only. Identity never rides the body.
- Postgres writes first. Redis fills, invalidations, locks, and the limiter follow best-effort. A cache fault never fails an RPC: reads degrade to Postgres and the limiter fails open.
- Ingest is idempotent on `event_id` alone. A duplicate answers `inserted:false` and changes nothing. Structurally invalid payloads answer `invalid_argument` before any insert.
- `ProcessBatch` claims one event at a time and commits the claim (incremented `attempts`, `claimed_at`) before processing it. An expired lease frees the row for reclaim; `FOR UPDATE SKIP LOCKED` keeps concurrent batches disjoint.
- Every payment row is keyed by environment (`sandbox` or `production`). Premium entitlement counts only rows in the configured `PADDLE_ENVIRONMENT`.
- Config resolves once at boot and freezes. A config change requires a restart.
- Probes promise nothing beyond Postgres: `/api/v1/health` proves only HTTP serving; `/api/v1/ready` additionally pings Postgres within 2s.
- Instrument names live in `internal/platform/observability/otel/constants.go`. That file is the contract. Dashboards query the names.
- The chats and inference surfaces are session-authenticated pass-throughs. A missing downstream URL installs a `Null` client that answers `unavailable`; the usage gate is the only local logic on that path, and it fails open except on a definitive exhausted allowance.

## Map

```text
services/users/
├── cmd/api/              boot entry point
├── cmd/healthcheck/      HTTP ready-probe binary for compose
├── internal/app/         boot composition, wiring, HTTP server, drain
├── internal/router/      gin engine, probes, six Connect mounts, interceptor chain
├── internal/handlers/    Connect faces, interceptors, probes, error mapping
├── internal/services/    auth, payments, usage use cases; chats/inference facades
├── internal/repository/  sqlc-backed Postgres stores, transactions, savepoints
├── internal/platform/    Postgres pool, Redis plane, downstream clients, observability
├── internal/config/      typed Config, Resolve, dev/prod planes
├── internal/models/      shared vocabulary: shapes, enums, sentinels
├── database/             versioned migrations (SQL functions) and sqlc queries
├── proto/                users.v1 contract in proto/users/; vendored chats/inference types
├── tests/                unit, integration, load
└── infra/                env templates and compose files
```

## References

| Question | File |
|---|---|
| Where does new code belong? What must boot and shutdown do? | [architecture](references/architecture.md) |
| How must the RPC edge accept, refuse, answer, and replay? | [api](references/api.md) |
| How do Postgres truth, the Redis overlay, payment claims, and retention interact? | [data](references/data.md) |
| Where do constants, sentinels, inputs, interfaces, and factories belong? | [conventions](references/conventions.md) |
| Which plane serves a boot? Which failures stop it? | [config](references/config.md) |
| What do traces, metrics, and logs record? What must never fail a request? | [observability](references/observability.md) |
| Which test suite answers which question? What actually skips? | [testing](references/testing.md) |
| How do local, Docker, migration, and load runs differ? Why did boot refuse? | [running](references/running.md) |

## Guardrails

- Commit templates only. Never commit a real `infra/environments/.env` or `infra/environments/.env.load` value.
- Drive the AWS secrets stack through Orbit only, per the `iac-config` and `orbit` skills. Never run a bare `terraform init` against `iac/config/terraform`.
- Do not share code across services. Do not import another service's package. Vendored `proto/chats/` and `proto/inference/` change only through `make proto-sync`.
- Code wins over the service `README.md` and `docs/` on conflict. This service has a `docs/` tree and no `specification/` tree; invent no specification tree.
- Never log a secret value, an API key, a session id presented as a credential, a password or hash, an OAuth token, or a payment payload body. New identity-bearing logs carry the short SHA-256 digest the limiter already uses.
- Do not add a second inbound credential carrier. Inbound authentication is `x-api-key` plus `X-Session-Id` alone; outbound provider bearer auth stays inside the platform clients.
- Do not hand-edit generated code. Schema changes are migrations, query changes regenerate through `make sqlc-generate`, proto changes regenerate through `make proto-sync` and `buf generate`.
- Do not turn a cache, lock, limiter, geo, or usage-gate fault into a Connect error. Those planes degrade; only a definitive verdict refuses.
- Add no cron, queue consumer, worker pool, or second streaming RPC. Ticks arrive as `PaymentWorkerService` and `UserService.Cleanup` calls; scale means more instances.

## Verification

- Run `make vet` and `make test-unit` from `services/users/` before handoff, and `make test` for the full suite. Integration tests skip without Docker, so a Dockerless green run proves unit paths only.
- Run `make coverage-check` only with Docker available. The gate is 95% over unit plus integration.

## Depth, in canonical docs

This service has a `docs/` tree; the service README is its index. Code wins where docs and code differ.

| Need | Go to |
|---|---|
| Migrations, expand/contract rule, stuck payment-event replay | `services/users/docs/concepts/data-model.md` |
| The 35-RPC wire contract | `services/users/docs/reference/rpc-api.md`, then `services/users/proto/users/` (chats/inference types vendored under `services/users/proto/chats/` and `proto/inference/`) |
| Boot, wiring, and every source-level contract | `services/users/docs/concepts/architecture.md`, then the code under `services/users/internal/` |
| Schema functions and generated queries | `services/users/docs/concepts/data-model.md`, then `services/users/database/migrations/`, `database/queries/`, `internal/platform/db/sqlc/` |
| Every env key, default, and fail-fast rule | `services/users/docs/getting-started/configuration.md`, then code in `services/users/internal/config/` |
| Every make target | `services/users/docs/reference/make.md`, then `services/users/Makefile` and `services/users/mk/` |
| Dashboards and alerts | the `iac-observability` skill |
| The secrets driver and manifest | the `orbit` and `iac-config` skills |
