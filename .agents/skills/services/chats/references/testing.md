# Testing: suite selection, fakes, integration gates, and the load rig

Use this file to pick a suite and place a new test. Pick the suite by the question under test.

## Suite selection

| Question | Suite | Command |
|---|---|---|
| Is the logic correct? | Unit: fakes in, no containers | `make test-unit` |
| Does the wired service behave against real Mongo and Redis? | Integration | `make test-integration` |
| Does the service hold under load shape? | k6 rig | `make load-test` / `make load-e2e` |

## Tree boundary

- `tests/unit/` holds black-box tests over exported APIs. A unit test wires fakes at the seams and binds no container and no live endpoint.
- `tests/integration/` holds the container-backed tree: `app/boot`, `platform/cache`, `platform/db`, `repository/chat`, `router`, and `services/chat`, sharing fixtures from `tests/integration/support/`.
- Mirror the source package inside `tests/unit/` when adding a unit test: `tests/unit/handlers/` for the Connect face, `tests/unit/services/chat/` for use cases, `tests/unit/config/` for config logic, `tests/unit/platform/observability/` for telemetry.
- Put a test that needs a live Mongo or Redis in integration. Put a test with injected fakes in unit.
- There is no integration config suite in the tree. Prod-plane logic is covered in unit against fake Secrets Manager and SSM clients.

## Fakes and seams

- Fake the repository, entries cache, and limiter at their interfaces for service tests. Use the `Null` cache, locker, and telemetry realizations to force the degraded paths.
- Substitute `tests/support.StubService` for handler and router tests. Assert the recorded input, including the owner the auth interceptor placed in context.
- Fake Secrets Manager and SSM clients at the adapter interfaces in `internal/config/adapters/interfaces.go`. Assert fetch inputs and returned maps; mock no SDK internals.
- Substitute a recording fake at the `Telemetry` seam for verdict assertions. Assert recorded counters, operations, and results on the fake.
- Keep test secrets as literals of 16 or more characters.

## Gates

- `make test` runs `go test ./...` across unit and integration trees.
- `make test-unit` runs `./tests/unit/...` only. Use it for logic iteration; it needs no Docker.
- `make test-integration` runs `./tests/integration/...` serialized with `-p 1`, so one container set is alive at a time.
- `make coverage-check` instruments `./internal/...` across unit and integration trees with `-p 1` and fails below 95% total coverage. It needs Docker: without containers the integration tree skips and the percentage drops under the gate.
- `go vet ./...` runs through `make vet`. Run it before handoff.

## Integration gates

- Shared fixtures start `mongo:8.0` and `redis:8-alpine` testcontainers under a 2-minute start budget. The support package probes Docker health once for 5s.
- A missing Docker daemon skips the container-backed tests. It does not fail them. Expect `make test-integration` and a Dockerless `make test` to pass with skips; never claim the container paths were proven without Docker.
- Per-test fixtures (`NewMongo`, `NewRedis`, then `Stop`) back the real outage and degraded cases: the suite stops a container mid-test rather than simulating the fault.
- Boot, router, repository, and service integration tests wire the real stack over those fixtures. A failure there is a wiring or persistence failure, not logic.

## Load rig selection

- Configure the rig from `infra/environments/.env.load` only. The `SCENARIO` line selects `smoke` or `load`, and `PROTOCOL` selects `http` (Connect over JSON) or `grpc` (native gRPC over h2c via reflection). No CLI flag and no shell variable overrides either.
- `make load-check` rejects a missing `.env.load`, a missing `infra/environments/.env`, and an unknown scenario before compose starts. It gates both `make load-test` and `make load-e2e`.
- `make load-test` runs service and k6 in compose on an isolated network with no host ports, with the local Mongo and Redis stacks brought up first. `make load-e2e` runs k6 alone against `API_URL` in the load file.
- Require `API_KEY` in the load file to equal the key the target service booted with. A mismatch surfaces as `unauthenticated` check failures.
- k6's exit code survives rig teardown in both commands. A green run is exit 0.

## Smoke scenario

- Run one VU and one iteration. Assert the health probe, one full lifecycle (create, write, read back, rename, delete, verify gone), the rejection matrix, and the burst-budget refusal. Threshold: `checks rate==1`.
- Treat any unexpected status as a run failure. The rejection matrix asserts exact codes per case: missing key, wrong key, and missing user id are `unauthenticated`; empty and over-long content, malformed cursor, and analysis without a state are `invalid_argument`; unknown and foreign chats are `not_found`.

## Load scenario

- Shape arrivals with `ramping-arrival-rate` over `STAGES` as `duration:target` pairs. `MAX_VUS` caps the pool.
- Apply the thresholds from the load file. Code defaults: p95 below 250ms (`CHATS_LOAD_P95_MS`), p99 below 500ms (`CHATS_LOAD_P99_MS`), success rate at least 0.99 (`CHATS_LOAD_MIN_SUCCESS_RATE`).
- One arrival is one self-contained conversation: create, one weighted workflow (read, write, or lifecycle per `CHATS_LOAD_MIX_*`), delete. Draw owners from a wide pool (`CHATS_LOAD_OWNERS`, default 4096) so the run stays off the per-owner limiter; a budget refusal counts separately and fails the run.
- Sample readiness every tenth arrival. A 503 there is backpressure, not a failure.

[Back to the briefing](../SKILL.md)
