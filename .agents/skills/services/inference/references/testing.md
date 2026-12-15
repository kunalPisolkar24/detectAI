# Testing: suite decisions

Use this file to pick a suite and to place a new test. Pick the suite by the question under test.

## Suite selection

| Question | Suite | Command |
|---|---|---|
| Is the logic correct? | Unit: fakes in, no app boot | `make test-unit` |
| Does the wired boot behave? | Integration: real `build()` and gRPC serving | `make test-integration` |
| Does the service hold under load shape? | k6 rig | `make load-test` / `make load-e2e` |

## Tree boundary

- `tests/unit/` holds pure logic tests with fakes. A unit test boots no production app, opens no serving lifecycle, and binds no port.
- `tests/integration/` drives the production boot path with stub models. An integration test asserts on wired behaviour: serving, auth, reflection, shedding, tracing, and config planes.
- Enforce the boundary in both directions. A test that needs the booted server belongs in integration. A test with injected fakes belongs in unit.
- Mirror the `app/` package layout inside `tests/unit/`. Place the test beside the corresponding unit area.
- Every test and typecheck make target depends on `proto` first. The wire tests import the generated stubs.

## Fakes

- Substitute the observability seam with `RecordingObservability` from `tests/support/observability.py` for use-case assertions. Assert recorded calls on the fake. Assert exported signals in the observability unit tests with the in-memory exporters in `tests/unit/observability/memory.py`.
- Fake AWS clients with plain objects against the client Protocols in `app/config/adapters/interfaces.py`. No test mocks boto3 internals.
- Build integration analysis through `tests/integration/boot/conftest.py`. The stub tokenizer, stub engine, and blocking engine exercise the real wiring without a session or a downloaded artifact.
- Keep the port shapes pinned. `tests/unit/test_ports.py` asserts the exact protocol attribute sets. A port drift fails there before boot.

## Integration pins and skips

- `tests/integration/conftest.py` pins `ENV_TYPE=dev`, a fixed test `API_KEY`, and a blank OTLP endpoint for every integration test. The blank endpoint normalizes to unset. Host telemetry settings never leak into the integration tier.
- The prod-plane integration test reaches the floci emulator on its fixed local address. An unreachable emulator skips the round-trip test. A reachable emulator with no seeded plane skips the round-trip test. A seeded-value mismatch fails the test.
- A dead prod endpoint fails loudly in the hermetic test. The typed error names the secret coordinate and the remedy string.
- Secret values never echo in assertions. Failures name the key.

## Gates

- `make test-cov` runs the full suite with coverage. The coverage gate is 95% (`fail_under` in `pyproject.toml`). A change that drops coverage below 95% fails the gate.
- `make test` is an alias for `make test-cov`.
- `make test-cov-unit` runs unit tests with coverage and `--cov-fail-under=0`. Use the unit coverage target for logic iteration. Use `make test-cov` before handoff.
- `make typecheck` runs basedpyright after stub generation.
- Run `ruff check` on changed Python files. Generated proto stubs stay excluded from ruff and basedpyright by `pyproject.toml`.

## Load rig

- Configure the rig from `infra/environments/.env.load` only. The `SCENARIO` line selects `smoke` or `load`. No CLI flag and no shell variable overrides the scenario.
- `make load-check` rejects an unknown scenario and a missing corpus before compose starts.
- Generate the corpus once per fresh tree with `make load-fixtures`. The generator writes under `tests/load/assets/` and self-checks every row through the real preprocessor. The manifest records observed chunk counts from preparation. A config change means regenerating the corpus.
- `make load-test` runs the service and k6 in compose on an isolated network with no host ports. `make load-e2e` runs k6 alone against the `GRPC_ADDR` in `.env.load`. `make load-down` removes the rig and the e2e leftovers.
- Smoke scenario: one VU, one iteration. Assert one unary verdict per configured model, one full stream per profile including the longest bucket, and the rejection matrix at the exact status per case. `checks rate==1` is the threshold. Any unexpected answer fails the run.
- Load scenario: `ramping-arrival-rate` shaped by the `INFERENCE_LOAD_STAGES` line. Thresholds come from `.env.load`: stream p95, stream p99, time-to-first-event p95, and minimum success rate.
- Treat `RESOURCE_EXHAUSTED` in a load run as backpressure. The rig records the shed in a dedicated counter and passes the stream check. A shed never counts as a stream failure.
- Service config for the rig container comes from `infra/environments/.env`. The k6 container receives `API_KEY` and `ENABLED_MODELS` through compose interpolation, not through a duplicated secret file.

[Back to the briefing](../SKILL.md)
