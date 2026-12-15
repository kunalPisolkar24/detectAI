# Testing

## Commands

| Command | What it runs |
| --- | --- |
| `make typecheck` | basedpyright (config in `pyproject.toml`) |
| `make test-unit` | `tests/unit` — pure logic, no boot, no models |
| `make test-integration` | `tests/integration` — config planes plus a real in-process gRPC boot with stub models |
| `make test-cov` | all of `tests/` with coverage over `app/`, 95% gate (`fail_under` in `pyproject.toml`) |
| `make test` | alias for `make test-cov` |
| `make test-cov-unit` | unit tests with a coverage report, no gate |
| `make test-cov-html` | all tests with a browsable report in `htmlcov/` |
| `make load-test` | containerised inference + k6 scenario (see below) |
| `make load-e2e` | k6 alone, against `GRPC_ADDR` in `infra/environments/.env.load` |

All test targets depend on `proto` (the wire tests import the generated stubs). `make help` prints the grouped target list. Coverage excludes the generated stubs in `proto/` (see `pyproject.toml`).

## Unit tests

`tests/unit/` mirrors `app/`: config, boot wiring and serving, handlers, preprocessing, engine, aggregation, model pull/load, observability. Fake tokenizers, sessions, and stores — no artifacts, no network.

Contract pin: `tests/unit/handlers/inference/test_contract.py` asserts the descriptor's package, both RPCs' message types, field sets, and event order. A proto change must update the docs and this test together.

## Integration tests

`tests/integration/` boots the real server over a gRPC channel (loopback port from the test settings):

- config: dev plane from dotenv (process-env `API_KEY` pinned by fixture, so the host file cannot leak in); prod plane through the floci emulator (skipped when the emulator is down or unseeded);
- boot: auth, health, reflection (dev only), load shedding, graceful shutdown — with stub engine and tokenizer;
- observability: the null seam and the wired seam.

These assert the edges unit tests cannot: interceptor order, port binding, health registration.

## Load and e2e

The k6 rig lives in `tests/load/`. Its corpus is generated once from a pinned dataset revision (`kpisolkar24/detectai-dataset`); the manifest records chunk counts produced by the real preprocessor, so a preprocessing/config change means regenerating it.

```sh
make load-env        # create infra/environments/.env.load from the template
make load-fixtures   # build the corpus once (gitignored)
make load-test       # inference + k6 on an isolated network
```

`SCENARIO` in `infra/environments/.env.load` selects `smoke` (assert-everything matrix: rejection cases plus one stream per length bucket) or `load` (ramping arrival rate over streaming). `RESOURCE_EXHAUSTED` counts as designed backpressure, not failure. Full manual: [tests/load/README.md](../../tests/load/README.md).

## Before you open a PR

```sh
poetry run ruff check . --select F,E --ignore E501
make test-cov
make typecheck
```

CI (`.github/workflows/inference.yaml`, on PRs to `main`/`staging` and pushes to those branches) runs the ruff check and `make test-cov`, then a containerised k6 smoke. `dev` itself triggers no workflows — verify locally.

## Next

- **[Make targets](../reference/make.md)** — every command in one table.
- **[Configuration](../getting-started/configuration.md)** — the values the tests pin.
