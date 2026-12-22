# Make Targets

`make help` prints the grouped list. The `Makefile` only includes fragments: `mk/local.mk`, `mk/tests.mk`, `mk/proto.mk`, `mk/docker.mk`, `mk/load.mk`.

## Local — `mk/local.mk`

| Target | Action |
| --- | --- |
| `help` | print every group below (defined in `Makefile`) |
| `install` | `poetry install` |
| `lock` | `poetry lock` — resolve and update `poetry.lock` |
| `env` | create `infra/environments/.env` from `infra/environments/.env.example` if missing |
| `clean` | remove `.pytest_cache`, `.ruff_cache`, and `__pycache__` / bytecode under `app/` |
| `run` | `poetry run python -m app.main` |

## Tests — `mk/tests.mk`

(All depend on `proto` first.)

| Target | Action |
| --- | --- |
| `typecheck` | `poetry run basedpyright` |
| `test` | alias for `test-cov` |
| `test-unit` | `pytest tests/unit -q` |
| `test-integration` | `pytest tests/integration -q` |
| `test-cov` | `pytest tests -q` with coverage over `app/`, term-missing report, 95% gate |
| `test-cov-unit` | unit tests with coverage report, gate disabled (`--cov-fail-under=0`) |
| `test-cov-html` | all tests with coverage + HTML report in `htmlcov/` |

## Codegen — `mk/proto.mk`

| Target | Action |
| --- | --- |
| `proto` | generate Python gRPC stubs (`*_pb2.py`, `*_pb2_grpc.py`) and type stubs (`*_pb2.pyi`) into `proto/inference/` from both `.proto` files |

## Images — `mk/docker.mk`

| Target | Action |
| --- | --- |
| `build` | `docker build --target <IMAGE> -t detectai-inference:<IMAGE> .` (`IMAGE=cpu\|gpu`, default `cpu`; any other value is a make error) |
| `up` | `docker compose up --build -d` — `compose.yml`, plus `compose.gpu.yml` when `IMAGE=gpu` |
| `down` | stop the selected Compose stack |

## Load — `mk/load.mk`

| Target | Action |
| --- | --- |
| `load-env` | create `infra/environments/.env.load` from the template if missing |
| `load-fixtures` | `poetry run python -m tests.load.generate` — regenerate the corpus under `tests/load/assets/` (gitignored) |
| `load-check` | guard used by `load-test`/`load-e2e`: `SCENARIO` must be `smoke\|load` and the corpus must exist |
| `load-test` | inference + k6 on an isolated network (`IMAGE=cpu\|gpu` selects the GPU overlay) |
| `load-e2e` | k6 alone, against the file's `GRPC_ADDR` |
| `load-down` | remove the rig and e2e leftovers (Compose projects `inference-load`, `e2e-inference`) |

The `SCENARIO` line in `infra/environments/.env.load` picks `smoke` or `load` (default `smoke` when unset). See the [load rig manual](../../tests/load/README.md).

## Next

- **[Quick Start](../getting-started/quickstart.md)** — the common path.
- **[Testing](../guides/testing.md)** — what each suite asserts.
