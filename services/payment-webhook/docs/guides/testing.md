# Testing

Three layers: unit (pure logic, fakes) · integration (real AWS-shaped planes) · load (real traffic).

| Question | Layer | Command |
|----------|-------|---------|
| Does this function do the right thing? | unit | `make test-unit` |
| Does the prod plane read what seeding writes? | integration | `make test-integration` |
| Does delivery really cross the queue? | integration | `make test-integration` |
| Behaviour under traffic? | load | `make load-test` / `make load-e2e` |
| Shared state safe under concurrency? | race | `make test-race` |

`make test` = unit + integration. Exit 0 = green. `make test-race` runs the full suite under the race detector (CI QA step, separate from the coverage run).

```mermaid
graph TB
    START(["start: what should this verify?"]) --> CH{"choose the layer"}
    CH -->|"a function or a class"| U["make test-unit<br/>pure logic, fakes, no app boot"]
    CH -->|"config against real AWS shape"| I["make test-integration<br/>the prod plane through floci"]
    CH -->|"the delivery against a real SQS"| Q["make test-integration<br/>the queue plane through testcontainers ElasticMQ"]
    CH -->|"the service under traffic"| L["make load-env<br/>then load-test or load-e2e"]
    U --> G{"exit 0?"}
    I --> G
    Q --> G
    L --> G
    G -->|"yes"| PASS["green: move on"] --> END(["end"])
    G -->|"no"| FAIL["read the failing case,<br/>fix, rerun"] --> END
```

## Unit — `make test-unit` (no Docker)

Black-box over exported APIs, one folder per component:

| Folder | Covers |
|--------|--------|
| `tests/unit/config/` | dotenv grammar, env-over-file, default path `infra/environments/.env`, flick wiring, `Resolve`, prod planes via fakes |
| `tests/unit/platform/validator/` | bounded-read vectors; signature classes (fresh/stale/future/tampered/malformed) |
| `tests/unit/handlers/` | status matrix 200/400/401/413/422/503/500 over the real validator + fake queue |
| `tests/unit/router/` | mounting, signed publish-through, 256 KiB clamp |
| `tests/unit/platform/queue/` | group ladder, dedup fallback, budget mapping, FIFO shape, fault mapping |
| `tests/unit/platform/observability/` | null vs wired boot, resource identity, delta wire shape against an in-process OTLP receiver |
| `tests/unit/app/boot/`, `app/server/` | composition root, lifecycle, graceful drain |

Pinned orderings: oversize + garbage signature → **413** (bound before auth); unsigned envelope violation → **401**, never 422 (auth before gate).

## Integration — `make test-integration`

- `tests/integration/config` — prod planes against the seeded floci emulator (`:4566`): the Secrets Manager blob and SSM tree exactly as Orbit's `payment-webhook-secrets` component seeds them (see [Secrets](secrets.md)). Skips (not fails) when floci is unreachable, `infra/environments/.env` is missing, or the secret is not seeded yet, so `make test` needs no running stack.
- `tests/integration/platform/queue` — testcontainers starts ElasticMQ (`softwaremill/elasticmq-native:1.7.1`, conf mirroring `iac/infra/docker/elasticmq/elasticmq.conf`); the harness assembles config → SQS adapter → router as `cmd/api` does and drives signed HTTP posts. Owns: body byte-for-byte + attributes, group ladder on `MessageGroupId`, dedup collapse, in-group FIFO order, 250 KiB/256 KiB edges, full rejection matrix leaving the queue sealed, stopped emulator → 503 + `Retry-After`. Skips when Docker is absent.

## Coverage

`make coverage` = unit + integration with `-coverpkg=./internal/...` (needs Docker), prints total. `make coverage-unit` needs no Docker. `make coverage-check` fails below **95%** (also the CI gate). `make coverage-html` writes `coverage.html`.

## Load + e2e — `make load-*`

k6 under `tests/load/`. Single lever: `infra/environments/.env.load` (template `.env.load.example`), `SCENARIO` line included; no CLI overrides. Full manual: [tests/load/README.md](../../tests/load/README.md).

```sh
make load-env        # create infra/environments/.env.load from the example
make load-test       # container rig: service + k6, isolated network (queue = running emulator)
make load-e2e        # k6 only, against API_URL in .env.load
make load-down       # tear down rig + e2e leftovers
```

```mermaid
graph LR
    START(["start: pick a target"]) -.-> RIG["load-test:<br/>the rig boots service + k6"]
    START -.-> E2E["load-e2e:<br/>k6 alone against any live target"]
    RIG --> RUN["k6 drives the scenario<br/>bodies built at run time"]
    E2E --> RUN
    RUN --> VERDICT{"thresholds and<br/>per-request assertions"}
    VERDICT -->|"within budget"| GREEN["green: exit 0"] --> END(["end"])
    VERDICT -->|"breach"| RED["non-zero exit:<br/>the run fails"] --> END
```

| Scenario | Shape | Pass criteria |
|----------|-------|---------------|
| `smoke` | 1 VU, 1 iteration: health, one 200 per profile, advisory row, full rejection matrix | every request asserts its exact answer |
| `load` | `ramping-arrival-rate` shaped by `STAGES` (ramp/spike/soak = data) | `p95 < 1000 ms`, `p99 < 2000 ms`, success ≥ 99% |

Smoke matrix: missing/stale/wrong-secret/malformed signature (401); oversize body (413); envelope 422s (missing `event_id`, null `data`, non-RFC3339 `occurred_at`, unparseable body). A readiness 503 during load counts as backpressure, not failure. Service verifies with `.env`'s secret; k6 signs with `.env.load`'s — they must match (template defaults agree).

Profiles (bodies built at run time, unique `event_id` per iteration, 64-slot subscription pool): small/mid/large 200 B→64 KiB → 200; near-limit ~250 KiB → 200; oversize ~284 KiB → 413.

Knobs (`.env.load`, defaults in `tests/load/lib/config.js`): `SCENARIO`, `STAGES`/`MAX_VUS`, `WEBHOOK_LOAD_PROFILES`, `WEBHOOK_LOAD_EVENT_TYPES`, `WEBHOOK_LOAD_POOL`, `WEBHOOK_LOAD_REQUEST_TIMEOUT`, `API_URL`/`PADDLE_WEBHOOK_SECRET`, `WEBHOOK_LOAD_P95_MS`/`P99_MS`/`MIN_SUCCESS_RATE`. `API_URL` empty defaults to `http://payment-webhook:8080` (rig service name).

## Next

- **[HTTP reference](../reference/http-api.md)** — every asserted status
- **[Configuration](../getting-started/configuration.md)** — keys the different-bound boots move
- **[Make Commands](../reference/make.md)** — target index
