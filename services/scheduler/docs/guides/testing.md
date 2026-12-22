# Testing

One layer exists: unit (pure logic, fakes, `httptest` servers). No integration or load tree — the prod planes and the users wire are exercised through fakes only.

| Question | Command |
|----------|---------|
| Does this function do the right thing? | `make test-unit` |
| Does the whole module pass? | `make test` (= `go test ./...`) |
| Is coverage still above the gate? | `make coverage-check` |

Exit 0 = green. No Docker, emulator, or running users service is needed for any suite.

```mermaid
graph TB
    START(["start: what should this verify?"]) --> CH{"choose the check"}
    CH -->|"a function or a job"| U["make test-unit<br/>fakes + httptest, no Docker"]
    CH -->|"the whole module"| ALL["make test<br/>go test ./..."]
    CH -->|"the coverage gate"| COV["make coverage-check<br/>fails below 95%"]
    U --> G{"exit 0?"}
    ALL --> G
    COV --> G
    G -->|"yes"| PASS["green: move on"] --> END(["end"])
    G -->|"no"| FAIL["read the failing case,<br/>fix, rerun"] --> END
```

## Unit — `make test-unit`

Black-box over exported APIs (`<package>_test`), one folder per component:

| Folder | Covers |
|--------|--------|
| `tests/unit/config/` | `Resolve` defaults/fail-fast/fallbacks, secret non-echo, dotenv grammar + default path, env-over-file, prod planes via fake AWS clients, disjoint-plane overlap, flick wiring |
| `tests/unit/jobs/` | registry contents; per-job path, request body, and counter mapping against an `httptest` users; failure propagation; malformed-response rejection; proto-duration rendering |
| `tests/unit/platform/runner/` | success/failure telemetry, unknown job, completion/failure log shape, per-job timeout budgets (real client against `httptest`) |
| `tests/unit/platform/usersclient/` | Connect headers and body, non-2xx `Error` decoding without secrets, 1 MiB cap, cancellation, malformed URL, marshal failure, downstream recording, read failure |
| `tests/unit/platform/observability/` | null boot leaves the engine untouched; wired boot pushes all three signals to an in-process OTLP receiver; adapter start-once guards; delta temporality |
| `tests/unit/app/boot/` | scheduler with no specs / bad spec / configured job; Lambda handler (missing job, known job, boot/load failures, telemetry failure); `Run` load/boot/spec failures; lifecycle drain order; `IsLambdaEnvironment` |
| `tests/unit/app/server/` | listen failure, drain reporting, graceful shutdown |
| `tests/unit/router/` | probe mounting and bodies (`/health`, `/ready`) |

Nothing skips: there are no environment-gated tests in the tree.

## How jobs are faked

Jobs face the `contracts.Poster` seam, but the suites go one step further: they wire the **real** `usersclient.Client` (with `NullTelemetry`) to an `httptest.Server` standing in for the users service, then assert the exact path, the decoded JSON body, and the mapped counters. The runner suite adds a counting fake `Telemetry` and captures zap output (observer core) to pin the `job completed` / `job failed` fields. Config suites fake the two AWS transport interfaces (`SecretsClient`, `ParametersClient`) structurally — no SDK mock framework.

## Coverage

`make coverage` = unit run with `-coverpkg=./internal/...`, prints the total. `make coverage-unit` is its alias. `make coverage-check` fails below **95%** (also the CI gate in `.github/workflows/scheduler.yaml`). `make coverage-html` writes `coverage.html`.

## Next

- **[Jobs and Users Contract](../reference/jobs-and-users-contract.md)** — the paths and bodies the suites assert
- **[Make Commands](../reference/make.md)** — target index
