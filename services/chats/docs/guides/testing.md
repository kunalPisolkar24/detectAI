# Testing

Three layers, hard boundary between them: unit tests hold pure logic with fakes; integration tests drive real datastores in containers; the load rig sends real traffic.

| Question | Layer | Command |
|----------|-------|---------|
| Does this function/codec do the right thing? | unit | `make test-unit` |
| Do the planes resolve/validate correctly (incl. prod, via fakes)? | unit | `make test-unit` |
| Does the Mongo/Redis path really work? | integration | `make test-integration` |
| How does the service behave under traffic? | load | `make load-test` / `make load-e2e` |

`make test` runs the whole Go suite module-wide. Green = exit 0 (`go test` and k6 both propagate failures).

```mermaid
graph TB
    START(["start: what should this verify?"]) --> CH{"choose the layer"}
    CH -->|"a function or codec"| U["make test-unit<br/>fakes, no Docker"]
    CH -->|"a store or a guard in situ"| I["make test-integration<br/>testcontainers Mongo + Redis"]
    CH -->|"the prod config plane"| P["make test-unit<br/>AWS fakes, no emulator needed"]
    CH -->|"the service under traffic"| L["make load-env then load-test / load-e2e"]
    U --> G{"exit 0?"}
    I --> G
    P --> G
    L --> G
    G -->|"yes"| PASS["green: move on"] --> END(["end"])
    G -->|"no"| FAIL["read the failing case,<br/>fix, rerun"] --> END
```

## Unit — fast and faked

Black-box over exported APIs, one folder per component. Pins: cursor strictness, bounds, analysis state machine, validation fields, interceptor chain, cache-null degradation, OTel boot against an in-process receiver, both config planes through fakes, fail-fast/fail-closed rules.

| Folder | Covers |
|--------|--------|
| `tests/unit/models/chat/` | cursor codec (strict decode, foreign chat), validation |
| `tests/unit/config/` | dotenv grammar + default path, env-over-file, dev/prod planes via fakes |
| `tests/unit/platform/db/` | connect + retry timing |
| `tests/unit/platform/cache/` | key builders, TTLs, limiter decision, null builds, lock/coalescer |
| `tests/unit/handlers/chat/` | status matrix, mapping, telemetry |
| `tests/unit/handlers/interceptors/timeout/` | RPC deadline, error pass-through |
| `tests/unit/handlers/probes/` | liveness/readiness incl. database failure |
| `tests/unit/router/` | mounting, interceptor order, rate-limit scopes + refusal metadata |
| `tests/unit/services/chat/` | use cases, validation, degraded cache, negative cache, lock path |
| `tests/unit/platform/observability/` | null vs wired boot, resource identity, instruments |
| `tests/unit/app/boot/`, `app/server/` | composition root, wiring, lifecycle, graceful drain |

## Integration — real containers

`make test-integration` is serialized (`-p 1`). `tests/integration/support` starts shared `mongo:8.0` + `redis:8-alpine` testcontainers (2 min start budget), **skips when Docker is unreachable**, and offers per-test fixtures whose `Stop()` kills the container for the real outage cases (Mongo outage, degraded cache). No floci/emulator tree exists — the prod plane is unit-tested through fakes only.

| Folder | Covers |
|--------|--------|
| `tests/integration/platform/db/`, `platform/cache/` | real drivers, plane behavior |
| `tests/integration/repository/chat/` | indexes, keyset paging, analysis state machine, replay edges, telemetry |
| `tests/integration/services/chat/` | cache hit/miss, Mongo outage, degraded cache |
| `tests/integration/router/` | RPCs through the real chain against real stores |
| `tests/integration/app/boot/` | composed service booting over the real plane |

A green `make test` needs no running stack: without Docker the integration tree skips rather than fails.

## Coverage

`make coverage` = unit + integration with `-coverpkg=./internal/...`, prints the total (needs Docker). `make coverage-unit` needs none. `make coverage-check` fails below **95%** (the CI gate in `.github/workflows/chats.yaml`); `make coverage-html` writes the browsable report.

## Load — traffic, not tests

k6 under `tests/load/`, one `infra/environments/.env.load` configures everything (`SCENARIO` included; no CLI overrides). Manual: [`tests/load/README.md`](../../tests/load/README.md).

```sh
make load-env        # create infra/environments/.env.load from the example
make load-test       # container rig: chats + k6 on an isolated network
make load-e2e        # k6 alone against API_URL
make load-down
```

`PROTOCOL` picks `http` (Connect JSON) or `grpc` (native gRPC/H2C via reflection). Probes stay HTTP.

| Scenario | Shape | Pass criteria |
|----------|-------|---------------|
| `smoke` | 1 VU, 1 iteration: health, full lifecycle, rejection matrix, forced burst refusal | every request asserts its exact answer |
| `load` | `ramping-arrival-rate` from `STAGES`; each arrival creates a chat, runs a weighted workflow, deletes it | thresholds from env: default `p95 < 250ms`, `p99 < 500ms`, success ≥ 99% |

Smoke rejection matrix maps the guards one-to-one: missing/wrong key, missing user id (`unauthenticated`); empty/oversized content, invalid cursor, analysis without state (`invalid_argument`); unknown/foreign chat (`not_found`); burst refusal (`resource_exhausted`). The owner pool (`CHATS_LOAD_OWNERS=4096`) keeps traffic off the limiter; exhausting it yields `chats_load_rate_limited` and fails the run. Readiness sampled every 10th arrival — a 503 is backpressure, not failure. k6's exit code survives teardown; green is exit 0.

## See also

- [RPC API](../reference/rpc-api.md) — codes the suites assert
- [Configuration](../getting-started/configuration.md) · [Make Commands](../reference/make.md)
