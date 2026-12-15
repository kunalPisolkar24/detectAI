# Make Commands

Run from `services/document-parser/`. `make help` prints the raw index (`help-local` + `help-docker` + `help-tests` + `help-load`). Targets live in `Makefile` plus four files in `mk/`.

```mermaid
graph LR
    START(["start: fresh clone"]) --> INST["make install"]
    INST --> ENV["make env<br/>edit the key in infra/environments/.env"]
    ENV --> RUN["make run<br/>or make build + make up"]
    RUN --> TEST["make test"]
    TEST --> END(["end: verified locally"])
    TEST -.->|"stress a running stack"| LOAD["make load-test<br/>or load-e2e"] --> END
    TEST -.->|"provision AWS reads"| AWS["orbit check → plan → apply<br/>(tools/orbit)"] --> END
```

Main line step by step: [Quick Start](../getting-started/quickstart.md).

## Local — `mk/local.mk`

| Target | Does |
|--------|------|
| `make run` | `uvicorn app.main:app --reload` on 0.0.0.0:8000, graceful shutdown 12 s (the default goal) |
| `make install` | `poetry install` |
| `make lock` | regenerate `poetry.lock` |
| `make env` | copy `.env.example` → `infra/environments/.env` if missing (never overwrites) |
| `make clean` | remove `.pytest_cache`, `.ruff_cache`, and `app/` bytecode |

## Docker — `mk/docker.mk`

Image `detectai-document-parser`; compose project `detectai-document-parser`. Env file: `infra/environments/.env` if present, else `.env.example` (interpolation only — the service's compose `env_file:` still requires `.env`).

| Target | Does |
|--------|------|
| `make build` | `docker build -t detectai-document-parser .` |
| `make up` | compose `up --build -d`, then `ps`. Shell `PORT=...` wins over the env file |
| `make down` | compose `down --remove-orphans` |
| `make logs` | compose logs `-f` for `document-parser` |
| `make ps` | compose `ps` |

## Tests — `mk/tests.mk`

| Target | Does |
|--------|------|
| `make test` | alias for `test-cov`: full suite with coverage, 95% gate (`fail_under` in `pyproject.toml`) |
| `make test-unit` | `pytest tests/unit -q` |
| `make test-integration` | `pytest tests/integration -q` |
| `make test-cov` | `pytest tests -q --cov=app --cov-report=term-missing` |
| `make test-cov-unit` | unit tests with coverage, gate disabled (`--cov-fail-under=0`) |
| `make test-cov-html` | full suite + HTML report in `htmlcov/` |
| `make typecheck` | `basedpyright` over `app/` and `tests/` |

## Load and e2e — `mk/load.mk`

Everything is configured in `infra/environments/.env.load`; `SCENARIO` (`smoke` or `load`) picks the k6 script. No CLI overrides — edit the file, rerun.

| Target | Does |
|--------|------|
| `make load-env` | create `.env.load` from `.env.load.example` if missing |
| `make load-fixtures` | regenerate the corpus in `tests/load/assets/` (gitignored) |
| `make load-test` | container rig (parser + k6, isolated network); k6 exit code survives teardown |
| `make load-e2e` | k6 only, against `API_URL` in `.env.load` |
| `make load-down` | remove rig and e2e leftovers |

Internal: `load-check` (order-only prerequisite of `load-test`/`load-e2e`) rejects an unknown `SCENARIO` or missing corpus before compose runs; `load-down-remote` is the e2e-cleanup step `load-down` delegates to first. The rig pins the parser's `restart: "no"` so a crashed parser stays down mid-run.

Next: [Quick Start](../getting-started/quickstart.md) · [Testing](../guides/testing.md) · [Infrastructure](../guides/infrastructure.md).
