# Testing

Three layers, hard boundary between them: unit tests hold pure logic with fakes; integration tests drive real Postgres/Redis in containers; the load rig sends real traffic.

| Question | Layer | Command |
|----------|-------|---------|
| Does this function/rule do the right thing? | unit | `make test-unit` |
| Do the planes resolve/validate correctly (incl. prod, via fakes)? | unit | `make test-unit` |
| Do the SQL functions, cache plane, and router really work? | integration | `make test-integration` |
| How does the service behave under traffic? | load | `make load-test` / `make load-e2e` |
| Shared state safe under concurrency? | race | `make test-race` |

`make test` runs the whole Go suite module-wide. Green = exit 0 (`go test` and k6 both propagate failures). `make test-race` runs the full suite under the race detector (CI QA step, separate from the coverage run).

```mermaid
graph TB
    START(["start: what should this verify?"]) --> CH{"choose the layer"}
    CH -->|"a function or rule"| U["make test-unit<br/>fakes, no Docker"]
    CH -->|"a store, guard, or SQL function in situ"| I["make test-integration<br/>testcontainers Postgres + Redis"]
    CH -->|"the prod config plane"| P["make test-unit<br/>AWS fakes, no emulator needed"]
    CH -->|"the service under traffic"| L["make load-env then load-test / load-e2e"]
    U --> G{"exit 0?"}
    I --> G
    P --> G
    L --> G
    G -->|"yes"| PASS["green: move on"] --> END(["end: layer verdict"])
    G -->|"no"| FAIL["read the failing case,<br/>fix, rerun"] --> END
```

## Unit — fast and faked

Black-box over exported APIs, one folder per component. Pins: dotenv grammar + default path (`infra/environments/.env`), config fail-fast/fallback matrix incl. downstream pairs and the OTel gate, both planes via fakes (SSM paging, SecureString refusal, overlap rejection), interceptor chain (api key, session expiry/revoke, client IP/UA, activity throttle, telemetry), handler mapping and error codes, Argon2 params bounds, OAuth verifier (Google signed tokens, GitHub fixtures), Paddle client error mapping, entitlement and usage-gate rules, payment transitions/validation/mutations, cache envelope/TTL/lock behavior, OTel boot against an in-process receiver.

| Folder | Covers |
|--------|--------|
| `tests/unit/config/` (+ `adapters/`, `planes/`) | Resolve rules, dotenv parse/default/malformed, dev/prod sources, factories |
| `tests/unit/handlers/` | auth/user, payments, chats, inference handlers; apierrors; probes; interceptors (auth, activity, client, telemetry) |
| `tests/unit/services/` | auth (+ cache), payments (mutations/reads), usage gate, chats/inference facades |
| `tests/unit/platform/` | cache (keys/client/coalescer/setup), clients (chats/inference/paddle/geo/device/transport), db, observability (null/wired/instruments/tracer), auth (oauth/password) |
| `tests/unit/models/auth/`, `tests/unit/repository/` | identity rules; pgutil error mapping, tx/savepoint scoping |
| `tests/unit/app/server/` | signal drain |

## Integration — real containers

`tests/integration/support` starts one shared `postgres:16-alpine` (initialized with every `database/migrations/*.up.sql`, db `users_db`) and one shared `redis:8-alpine` per test binary via testcontainers (2 min start budget), **skipping when Docker is unreachable**. `make test-integration` runs serialized (`-p 1`) so one container set is alive at a time. `NewStack` wires the full router against the fixtures; `ResetPostgres` truncates all tables and `FlushRedis` flushes between tests. No floci/emulator tree exists — the prod plane is unit-tested through fakes only.

| Folder | Covers |
|--------|--------|
| `tests/integration/repository/auth|payments|usage/` | SQL functions end-to-end: register/session lifecycle, payment upserts/claims/cleanup, usage consume |
| `tests/integration/platform/db/`, `platform/cache/` | real pgxpool + Redis plane (store/lock/limiter) |
| `tests/integration/router/` | RPCs through the real interceptor chain against real stores |
| `tests/integration/app/boot/` | composed service booting over the real plane |

A green `make test` needs no running stack: without Docker the integration tree skips rather than fails — so a Dockerless green run proves unit paths only.

## Coverage

`make coverage` = unit + integration with `-coverpkg=./internal/...`, prints the total (needs Docker). `make coverage-unit` needs none. `make coverage-check` fails below **95%** (the CI gate in `.github/workflows/users.yaml`); `make coverage-html` writes the browsable report.

## Load — traffic, not tests

k6 under `tests/load/`, one `infra/environments/.env.load` configures everything (`SCENARIO` line included; no CLI overrides). Manual: [`tests/load/README.md`](../../tests/load/README.md) — workload mix, smoke lifecycle assertions, downstream rig (`DOWNSTREAM_SERVICES=true` joins real chats + inference containers), and knobs.

```sh
make load-env        # create infra/environments/.env.load from the example
make load-test       # container rig: users + k6 on an isolated network (Postgres/Redis are the running local stacks; Mongo joins when downstream is on)
make load-e2e        # k6 alone against the file's API_URL
make load-down
```

Transport is Connect JSON over HTTP/1.1 (the server mounts no reflection/h2c). `AnalyzeDocument` streams as `application/connect+json` frames.

| Scenario | Shape | Pass criteria |
|----------|-------|---------------|
| `smoke` | 1 VU, 1 iteration: probes, full auth/session lifecycle, payments state machine via premium flips, downstream rows, rejection matrix, read/write budget exhaustion | every request asserts its exact answer |
| `load` | `ramping-arrival-rate` from `STAGES` (template: 20s peaking at 2 arrivals/s, VU cap 10); each arrival is one fresh account running a weighted workflow | `p95 < USERS_LOAD_P95_MS` (500), `p99 < USERS_LOAD_P99_MS` (1000), success ≥ 99% |

## See also

- [RPC API](../reference/rpc-api.md) — codes the suites assert
- [Configuration](../getting-started/configuration.md) · [Make Commands](../reference/make.md)
