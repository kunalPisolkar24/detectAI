# Testing: suite selection, fakes, integration gates, and the load rig

Use this file to pick a suite and place a new test. Pick the suite by the question under test.

## Suite selection

| Question | Suite | Command |
|---|---|---|
| Is the logic correct? | Unit: fakes in, no emulator | `make test-unit` |
| Does the wired service behave against real AWS-shaped planes? | Integration | `make test-integration` |
| Does the service hold under load shape? | k6 rig | `make load-test` / `make load-e2e` |

## Tree boundary

- `tests/unit/` holds black-box tests over exported APIs. A unit test wires fakes at the seams and binds no emulator and no AWS endpoint.
- `tests/integration/config/` drives the prod read path against the floci emulator. `tests/integration/platform/queue/` boots the real router against a testcontainers ElasticMQ.
- Mirror the source package inside `tests/unit/` when adding a unit test: `tests/unit/platform/queue/` for queue logic, `tests/unit/config/` for config logic, `tests/unit/handlers/` for the ingress face.
- Put a test that needs a live queue or a seeded plane in integration. Put a test with injected fakes in unit.

## Fakes and seams

- Fake the `queue.Queue` interface and pass the fake through `queue.NewService` for handler tests. The handler depends on the concrete service; never construct the handler around a bare fake queue.
- Fake the SQS client at the `queue.SQSClient` seam for adapter tests. Assert the recorded `SendMessageInput`, including attributes and fault mapping.
- Fake Secrets Manager and SSM clients at the adapter interfaces in `internal/config/adapters/interfaces.go`. Assert fetch inputs and returned maps; mock no SDK internals.
- Substitute the telemetry seam with a recording fake for verdict assertions. Assert recorded counters, spans, and reasons on the fake.
- Use an in-process OTLP receiver for wired-boot tests. Assert the three signal paths arrive and decode the resource attributes from the gzipped payload.
- Keep test secrets as literals of 16 or more characters. Tests sign real bodies with the same helper shape the handler verifies.

## Gates

- `make test` runs `go test ./...` across unit and integration trees.
- `make test-unit` runs `./tests/unit/...` only. Use it for logic iteration.
- `make test-integration` runs `./tests/integration/...`. It requires Docker for the queue suite. See the gate rules below.
- `make coverage-check` instruments `./internal/...` across unit and integration trees and fails below 95% total coverage.
- `go vet ./...` runs through `make vet`. Run it before handoff.

## Integration gates

- The prod-plane test dials `127.0.0.1:4566` for one second. An unreachable floci endpoint skips the test. A missing env file also skips it.
- The prod-plane test reads `infra/environments/.env` relative to the service tree; it skips when that file is missing or the seeded secret is absent.
- The queue suite defines a Docker reachability helper and never calls it. A missing Docker daemon fails the suite in container setup. Expect `make test-integration` and `make test` to fail without Docker. Never claim a green full run without Docker.
- The queue suite serializes nothing by itself. Only the combined `coverage` target passes `-p 1`.

## Load rig selection

- Configure the rig from `infra/environments/.env.load` only. The `SCENARIO` line selects `smoke` or `load`. No CLI flag and no shell variable overrides the scenario.
- `make load-check` rejects a missing `.env.load`, a missing `infra/environments/.env`, and an unknown scenario before compose starts.
- `make load-test` runs service and k6 in compose on an isolated network with no host ports. `make load-e2e` runs k6 alone against `API_URL` in the load file.
- Require `PADDLE_WEBHOOK_SECRET` in the load file to equal the secret the target service booted with. The rig checks non-empty only; a mismatch surfaces as 401 check failures.

## Smoke scenario

- Run one VU and one iteration. Assert the health probe, one 200 per hardcoded profile, the configured profile mix when it adds a novel profile, the advisory row, and the full rejection matrix. Threshold: `checks rate==1`.
- Treat any unexpected status as a run failure. The rejection matrix asserts exact statuses per case: four 401 classes, oversize 413, and the 422 envelope rows.

## Load scenario

- Shape arrivals with `ramping-arrival-rate` over `STAGES` as `duration:target` pairs. The first target seeds the start rate. `MAX_VUS` caps the pool.
- Apply the thresholds from the load file. Code defaults: p95 below 1000 ms (`WEBHOOK_LOAD_P95_MS`), p99 below 2000 ms (`WEBHOOK_LOAD_P99_MS`), success rate at least 0.99 (`WEBHOOK_LOAD_MIN_SUCCESS_RATE`).
- Build every body at runtime as a deterministic padded envelope. Give every iteration a unique `event_id`. Rotate subscription, customer, transaction, and user ids over a pool (default 64) so FIFO groups spread.
- Sample readiness every tenth arrival. The app ready handler returns 200 only, so the rig accepts 200 or 503 as reachable and counts non-200 separately.

## Profile sizes

| Profile | Target bytes |
|---|---|
| `small` | 200 |
| `mid` | 4096 |
| `large` | 65536 |
| `near-limit` | 256000 |
| `oversize` | 290 KiB |

[Back to the briefing](../SKILL.md)
