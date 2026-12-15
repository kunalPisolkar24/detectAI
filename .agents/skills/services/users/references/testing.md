# Testing: suite selection, fakes, integration gates, and the load rig

Use this file to pick a suite and place a new test. Pick the suite by the question under test.

## Suite selection

| Question | Suite | Command |
|---|---|---|
| Is the logic correct? | Unit: fakes in, no containers | `make test-unit` |
| Does the wired service behave against real Postgres and Redis? | Integration | `make test-integration` |
| Does the service hold under load shape? | k6 rig | `make load-test` / `make load-e2e` |

## Tree boundary

- `tests/unit/` holds black-box tests over exported APIs. A unit test wires fakes at the seams and binds no container and no live endpoint.
- `tests/integration/` holds the container-backed tree: `app/boot`, `platform/cache`, `platform/db`, `repository/{auth,payments,usage}`, and `router`, sharing fixtures from `tests/integration/support/`.
- Mirror the source package inside `tests/unit/` when adding a unit test: `tests/unit/handlers/` for the Connect faces and interceptors, `tests/unit/services/{auth,payments,usage,chats,inference}/` for use cases, `tests/unit/config/` (with `adapters/`, `factories/`, `planes/` under it) for config logic, `tests/unit/platform/observability/` for telemetry, `tests/unit/repository/pgutil/` for error translation.
- Put a test that needs a live Postgres SQL function, a claim race, or a real Redis lock in integration. Put a test with injected fakes in unit.
- There is no integration config suite in the tree. Prod-plane logic is covered in unit against fake Secrets Manager and SSM clients.

## Fakes and seams

- Fake the repository interfaces (`auth.UserRepository`, `auth.SessionRepository`, the payments repositories, `usage.UsageCounterRepository`) for service tests. Use the `Null` cache store, locker, limiter, telemetry, geo locator, and downstream clients to force the degraded paths.
- Substitute the service interfaces in `internal/services` for handler tests; assert the recorded input, including the owner the auth interceptor placed in context. The integration support package wires the real router the same way `newRouter` does, with `Null` Paddle/chats/inference clients and a discard logger.
- Fake Secrets Manager and SSM clients at the adapter interfaces in `internal/config/adapters/interfaces.go`. Assert fetch inputs and returned maps; mock no SDK internals.
- Substitute a recording fake at the `Telemetry` seam for verdict assertions. Assert recorded counters, operations, reasons, and outcomes on the fake; the fake carries the interface contract, so a drifted method fails compilation.
- Fake downstream HTTP at the client seam (`httptest` servers for chats/inference framing, Paddle-shaped JSON for the Paddle client, provider-shaped JSON for OAuth). Assert headers (`x-api-key`, `x-user-id` outbound to chats, bearer outbound to providers), paths, and fault mapping; mock no SDK internals.
- Keep test secrets as literals of 16 or more characters (`TestAPIKey` in the integration support package is the pattern).

## Gates

- `make test` runs `go test ./...` across unit and integration trees.
- `make test-unit` runs `./tests/unit/...` only. Use it for logic iteration; it needs no Docker.
- `make test-integration` runs `./tests/integration/...` serialized with `-p 1`, so one container set is alive at a time.
- `make coverage-check` instruments `./internal/...` across unit and integration trees with `-p 1` and a 900s timeout, and fails below 95% total coverage. It needs Docker: without containers the integration tree skips and the percentage drops under the gate. `make coverage-unit` measures the unit tree alone and gates nothing.
- `go vet ./...` runs through `make vet`. Run it before handoff.

## Integration gates

- Shared fixtures start `postgres:16-alpine` (database `users_db`, every `database/migrations/*.up.sql` applied as init scripts) and `redis:8-alpine` testcontainers under a 2-minute start budget. The support package probes Docker health once for 5s.
- A missing Docker daemon skips the container-backed tests through the `Postgres`/`Redis` fixture helpers. It does not fail them. Expect `make test-integration` and a Dockerless `make test` to pass with skips; never claim the container paths were proven without Docker.
- Per-test fixtures truncate every public table (`ResetPostgres`) and flush Redis (`FlushRedis`) so the shared containers stay clean between tests; the support `Main` terminates both under a 30s budget.
- Boot, router, repository, and cache integration tests wire the real stack over those fixtures. A failure there is a wiring, migration, or persistence failure, not logic.

## Load rig selection

- Configure the rig from `infra/environments/.env.load` only. The `SCENARIO` line selects `smoke` or `load`, and `DOWNSTREAM_SERVICES` selects whether the chats/inference profile joins the rig. No CLI flag and no shell variable overrides either; compose injects the file wholesale into the k6 container.
- `make load-check` rejects a missing `.env.load`, a missing `infra/environments/.env`, an unknown scenario, and an invalid `DOWNSTREAM_SERVICES` before compose starts. It gates both `make load-test` and `make load-e2e`. `make load-env` creates the load file from its example only when missing.
- `make load-test` brings up the local Postgres and Redis stacks and applies migrations first, then runs users plus k6 in compose on an isolated network with no host ports. `DOWNSTREAM_SERVICES=true` additionally starts the local Mongo stack and adds the chats/inference profile. `make load-e2e` runs k6 alone against `API_URL` in the load file.
- Require `API_KEY` in the load file to equal the key the target service booted with. A mismatch surfaces as `unauthenticated` check failures.
- k6's exit code survives rig teardown in `load-test` (`load-down` removes the rig and e2e leftovers). A green run is exit 0.
- There is no protocol lever: the rig speaks Connect JSON over HTTP/1.1 only, because the users server is HTTP/1.1-only. Streaming `AnalyzeDocument` is exercised through buffered Connect frames, and downstream shed trailers count as backpressure, not failure.

## Smoke scenario

- Run one VU and one iteration. Assert the health probe, the auth/session lifecycle (register, duplicate, login, current-session flag, revoke, logout-all epoch), the payments state machine (ingest duplicate `inserted:false`, malformed-payload rejection, customer-resolved subscription flips premium, stale cancel ignored, fresh cancel, sweep), the rejection matrix, and the read and write budget rows. Threshold: `checks rate==1`.
- Treat any unexpected status as a run failure (`fail()` aborts the pass). The rejection matrix asserts exact codes per case: missing key, wrong key, and refused sessions are `unauthenticated`; empty or oversized credentials, malformed ids, bad payment payloads, and zero batch limits are `invalid_argument`; duplicate register is `already_exists`; an unconfigured downstream is `unavailable`.
- With `DOWNSTREAM_SERVICES=false` (the default) the facade rows assert the deterministic `503 unavailable` from the installed `Null` clients, including the streaming trailer. With it on, the same rows drive the real chats and inference containers.

## Load scenario

- Shape arrivals with `ramping-arrival-rate` over `STAGES` as `duration:target` pairs. `MAX_VUS` caps the pool, hard-capped at 10 in the scenario code.
- Apply the thresholds from the load file. Code defaults: p95 below 500ms (`USERS_LOAD_P95_MS`), p99 below 1000ms (`USERS_LOAD_P99_MS`), success rate at least 0.99 (`USERS_LOAD_MIN_SUCCESS_RATE`).
- One arrival is one self-contained account: register a unique tagged email, run one weighted workflow (`USERS_LOAD_MIX_*`: read, auth, session, ingest, batch, downstream when on), then log out. Payment assertions in the batch workflow are shape-only — the queues are global, so concurrent arrivals legitimately change the counts. The rig forces payment environment `sandbox`; a non-sandbox `USERS_LOAD_PAYMENT_ENV` refuses to run.
- Sample readiness every tenth arrival. A 503 there is recorded as backpressure, not a failure. A 429 outside the smoke budget rows counts separately and fails the run.

[Back to the briefing](../SKILL.md)
