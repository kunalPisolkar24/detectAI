# Testing: suite selection, fakes, gates, and what never skips

Use this file to pick a suite and place a new test. This service has one suite: black-box unit tests under `tests/unit/`. Pick by the question under test, not by a second trapdoor.

## Suite selection

| Question | Suite | Command |
|---|---|---|
| Is the logic correct? | Unit: fakes and `httptest` stubs in, no emulator | `make test-unit` |
| Does the whole wired module hold? | Same unit tree, module-wide run | `make test` |
| Does coverage clear the gate? | Unit coverage over `./internal/...` | `make coverage-check` |

## Tree boundary

- `tests/unit/` holds every test in this service. There is no integration tree and no load rig. `make test` (`go test ./...`) and `make test-unit` (`go test ./tests/unit/...`) run the same tests today; keep new tests under `tests/unit/` so both stay equivalent.
- Mirror the source package inside `tests/unit/` when adding a test: `tests/unit/jobs/` for job logic, `tests/unit/platform/runner/` for the runner, `tests/unit/platform/usersclient/` for the wire, `tests/unit/app/boot/` for boot, cron, and Lambda wiring, `tests/unit/router/` for probes.
- Config tests sit flat under `tests/unit/config/` (`config_test.go`, `planes_test.go`, `factories_test.go`) covering `Resolve`, both plane sources, and the factories together.
- Put a test that needs a live users service behind the real client in unit with an `httptest` stub. No test in this tree needs Docker, a seeded plane, or a Lambda runtime emulator.

## Fakes and seams

- Drive jobs through the real `usersclient.Client` against an `httptest` users stub. Assert the path, the decoded body keys and values, and the mapped `Result` (`TestJobsPostExpectedRequests` in `tests/unit/jobs/`).
- Fake the `Telemetry` interface with a recording fake for runner assertions. Assert tracked, recorded, and failure counts and the last job and status (`TestRunnerSuccessAndTelemetry`). The fake carries a compile-time `var _ observability.Telemetry` assertion.
- Assert wire contract at the client seam: method, path, `x-api-key`, `Connect-Protocol-Version`, and `Content-Type` headers, plus no secret in a non-2xx error (`TestPostSendsConnectHeadersAndBody`, `TestPostReportsNonSuccessWithoutSecrets`).
- Fake Secrets Manager and SSM clients at the adapter interfaces in `internal/config/adapters/interfaces.go`. Assert fetch inputs and returned maps; mock no SDK internals.
- Use an in-process OTLP receiver for wired-boot tests. Assert the three signal paths arrive and decode resource attributes from the gzipped payload (`TestWiredBootPushesAllSignals`). Assert the null boot leaves a gin engine untouched (`TestNullBootLeavesTheEngineUntouched`).
- Capture `slog` into a buffer for runner log assertions. Restore the previous default in cleanup.
- Keep test secrets as literals of 16 or more characters. Tests set `ENV_TYPE`, `USERS_BASE_URL`, and `USERS_API_KEY` with `t.Setenv` for boot and Lambda handler tests.

## Gates

- `make test-unit` runs `./tests/unit/...` only. Use it for logic iteration.
- `make test` runs `go test ./...` module-wide.
- `make coverage` instruments `./internal/...` from the unit tree into `coverage.out` and prints the total. `make coverage-unit` is the same target. `make coverage-html` additionally writes `coverage.html`.
- `make coverage-check` fails below 95% total unit coverage. The gate counts unit tests only; there is no integration contribution to hide behind.
- `go vet ./...` runs through `make vet`. Run it before handoff.

## What never skips

- No test calls `t.Skip`, and no test requires Docker. The prod-plane and queue-emulator patterns from sibling services do not exist here; plane behavior is faked at the adapter interfaces.
- Boot tests bind a loopback listener and signal the test process itself (`TestRunServesUntilTermination`). They need no external service.
- Router and server tests stay in-process: probe bodies, listen failure, and drain reporting (`TestProbes`, `TestRunReturnsListenFailure`, `TestShutdownDrainsTheServer`).
- Never claim a Docker-gated suite for this service. If a future test needs a live dependency, it earns a new tree and a gate line here in the same commit.

## Load-shaped questions

- There is no k6 rig, no load make target, and no `.env.load` contract for this service. Load evidence belongs to the users service and the `iac` observability stack.
- Answer latency questions from the job and downstream duration histograms, not from a local rig. See [observability](observability.md).

[Back to the briefing](../SKILL.md)
