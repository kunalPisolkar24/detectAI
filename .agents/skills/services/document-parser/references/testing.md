# Testing: suite decisions

Use this file to pick a suite and to place a new test. Pick the suite by the question under test.

## Suite selection

| Question | Suite | Command |
|---|---|---|
| Is the logic correct? | Unit: fakes in, no app boot | `make test-unit` |
| Does the wired app behave? | Integration: real lifespan boot | `make test-integration` |
| Does the service hold under load shape? | k6 rig | `make load-test` / `make load-e2e` |

## Tree boundary

- `tests/unit/` holds pure logic tests with fakes. A unit test boots no app, opens no lifespan, and binds no port.
- `tests/integration/` boots the production app through the real lifespan. An integration test asserts on wired behaviour: settings in `app.state`, middleware order, verdict recordings.
- Enforce the boundary in both directions. A test that needs `app.state` belongs in integration. A test with injected fakes belongs in unit.
- Mirror the `app/` package layout inside `tests/unit/`. Place the test beside the corresponding unit area.

## Fakes

- Substitute the observability seam with `RecordingObservability` from `tests/support/observability.py` for route-level assertions. Assert recorded calls on the fake. Assert exported signals in the observability unit tests with the in-memory harness in `tests/unit/observability/memory.py`.
- Fake AWS clients with plain objects against the client Protocols in `config/adapters/interfaces.py`. No test mocks boto3 internals.
- Build document fixtures through `tests/support/documents.py`. Do not hand-assemble PDFs, DOCX containers, or invalid bodies inside a test method.

## Gates

- `make test` runs the full pytest suite with coverage. The coverage gate is 95% (`fail_under` in `pyproject.toml`). A change that drops coverage below 95% fails the gate.
- `make test-unit` runs unit tests only, with no coverage gate. Use `make test-unit` for logic iteration. Use `make test` before handoff.
- `make typecheck` runs basedpyright over `app/` and `tests/`.
- Run `ruff check` on changed Python files.

## Load rig

- Configure the rig from `infra/environments/.env.load` only. The `SCENARIO` line selects `smoke` or `load`. No CLI flag and no shell variable overrides the scenario.
- `make load-check` rejects an unknown scenario and a missing corpus before compose starts.
- Generate the corpus once per fresh tree with `make load-fixtures`. The generator writes under `tests/load/assets/` and self-checks every generated file through the real pipeline. The generated manifest describes observed behaviour, never intended behaviour.
- `make load-test` runs parser and k6 in compose on an isolated network with no host ports. `make load-e2e` runs k6 alone against the `API_URL` in `.env.load`. `make load-down` removes the rig and the e2e leftovers.
- Smoke scenario: one VU, one iteration. Assert the probes, one 200 extraction per format, and the full rejection matrix at the exact pinned status per case. `checks rate==1` is the threshold. Any unexpected answer fails the run.
- Load scenario: `ramping-arrival-rate` shaped by the `STAGES` line. Default thresholds: p95 below 1500 ms (`DOCPARSER_LOAD_P95_MS`), p99 below 3000 ms (`DOCPARSER_LOAD_P99_MS`), success rate at least 0.99 (`DOCPARSER_LOAD_MIN_SUCCESS_RATE`).
- Treat a readiness 503 during a load run as backpressure. The rig accepts 200 or 503 as reachable. Record the 503; do not fail the run on the 503 alone.
- The parser knobs in `.env.load` reach the parser and the rig from the same file. Raising `UPLOAD_LIMIT_BYTES` in the file moves the parser cap and the smoke 413 case together.

[Back to the briefing](../SKILL.md)
