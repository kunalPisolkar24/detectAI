# Testing

Hard boundary: unit = pure logic with fakes, no app boot. Integration = production app, real lifespan boot. Load = k6 traffic against a running service.

| Question | Layer | Command |
|----------|-------|---------|
| Does this function do the right thing? | unit | `make test-unit` |
| What does a caller receive? | integration | `make test-integration` |
| Does it type-check? | static | `make typecheck` (basedpyright, `app/` + `tests/`) |
| How does it behave under traffic? | load | `make load-test` / `make load-e2e` |

`make test` = unit + integration (`test-cov`, 95% gate). Failures exit non-zero.

```mermaid
graph TB
    START(["start: what should this verify?"]) --> CH{"choose the layer"}
    CH -->|"a function or a class"| U["make test-unit<br/>pure logic, fakes, no app boot"]
    CH -->|"endpoint behavior over real wires"| I["make test-integration<br/>production app, real lifespan boot"]
    CH -->|"the service under traffic"| L["make load-env + make load-fixtures<br/>then make load-test or load-e2e"]
    U --> G{"exit 0?"}
    I --> G
    L --> G
    G -->|"yes"| PASS["green: move on"] --> END(["end"])
    G -->|"no"| FAIL["read the failing case,<br/>fix, rerun"] --> END
```

## Unit (`tests/unit/`)

One folder per component. Pins: constant-time key compare, config plane merges, fail-closed coercion, cleaning rules, deadline/cap, metric mapping, boot wiring.

| Folder | Covers |
|--------|--------|
| `tests/unit/test_boot.py` | lifespan: settings resolved once, pipeline wired, shutdown flush |
| `tests/unit/api/` | versioned route surface: paths, guard, open probes |
| `tests/unit/middlewares/` | key comparison, telemetry bracket, transport-refusal recording |
| `tests/unit/processing/` | pipeline facade: every verdict folded and re-raised |
| `tests/unit/processing/validation/` | strategy claims/declines, diagnosis sniffer, registry order |
| `tests/unit/processing/extraction/` | cleaning, deadline + cap ownership, per-strategy behavior |
| `tests/unit/config/` | dotenv/env merges, plane factory, settings validation, AWS adapters |
| `tests/unit/observability/` | adapters, resource, null-vs-wired build, instrument mapping (+ `memory.py` fake) |

## Integration (`tests/integration/`)

`tests/integration/extract/conftest.py` pins `ENV_TYPE=dev`, a known `API_KEY`, and empty `OTEL_EXPORTER_OTLP_ENDPOINT` before the module-scoped client boots the real lifespan — deterministic on any host.

| Suite | Pins |
|-------|------|
| `extract/test_gate` | every credential outcome: indistinguishable 401s, nothing leaked |
| `extract/test_input` | bounded read, multipart forms, sniffed-vs-declared types, exact wire shapes |
| `extract/test_document_bounds` | admission verdicts end to end with shrunken bounds (413 names its limit, 422 generic) |
| `extract/test_lifecycle` | budget and cap through the route: 200 inside, 504 over, `truncated` flipped in 200 bodies |
| `extract/test_observability_boot` | endpoint unset → `NullObservability` installed on the real lifespan |
| `extract/test_verdict_recordings` | every verdict recorded on the seam; 401 records nothing |
| `config/test_prod_plane` | prod plane round-trip through the local emulator (127.0.0.1:4566); skips when unreachable |

## Load + e2e (`tests/load/`)

One file configures everything: `infra/environments/.env.load` (template `.env.load.example`, created by `make load-env`). No CLI overrides.

```sh
make load-env        # create .env.load from the example
make load-fixtures   # generate the corpus once (gitignored)
make load-test       # container rig: parser + k6 on an isolated network
make load-e2e        # k6 only, against API_URL in .env.load
make load-down       # tear the rig down
```

```mermaid
graph LR
    START(["start: pick a target"]) -.-> RIG["make load-test:<br/>rig boots its own parser + k6"]
    START -.-> E2E["make load-e2e:<br/>k6 alone against any live target"]
    RIG --> RUN["k6 drives the scenario<br/>out of the generated corpus"]
    E2E --> RUN
    RUN --> VERDICT{"thresholds and<br/>per-request assertions"}
    VERDICT -->|"within budget"| GREEN["green: exit 0"] --> END(["end"])
    VERDICT -->|"breach"| RED["non-zero exit:<br/>the run fails"] --> END
```

| Scenario (`SCENARIO` in `.env.load`) | Shape | Pass criteria |
|----------|-------|---------------|
| `smoke` | 1 VU, 1 iteration: health, one 200 per format (short txt/pdf/docx), then the rejection matrix | every request asserts its exact status |
| `load` | `ramping-arrival-rate`; stages from `STAGES` (`duration:arrivals/s`, e.g. `5s:1,10s:2,5s:0`), VU pool capped by `MAX_VUS` | checks ≥ `DOCPARSER_LOAD_MIN_SUCCESS_RATE` (0.99), p95 < `DOCPARSER_LOAD_P95_MS` (1500), p99 < `DOCPARSER_LOAD_P99_MS` (3000) |

Smoke rejection matrix (`negativePayloads()` in `tests/load/lib/files.js`): missing/wrong key (401), oversized raw body (413), multipart without `file` (422), and the invalid corpus below at its pinned status. During `load`, every 10th arrival also samples `/ready`: 200 or 503 passes the check; non-200 increments the `notReady` metric.

### Generated corpus

`make load-fixtures` (`tests/load/generate.py`) writes `tests/load/assets/` from a deterministic grammar and self-checks every file through the real pipeline/route; `manifest.json` records observed vs pinned answers and generation fails on drift. Binaries are gitignored — regenerate after fixture or knob changes.

| Tier | Byte target | Default answer |
|------|-------------|----------------|
| `short` | 4,096 | 200 |
| `mid` | 512,000 | 200 |
| `long` | 2,900,000 | 200, `truncated: true`, exactly 1,000,000 chars at default cap |
| `oversize` | 8,000,000 | 413 (valid content over the 3 MiB body bound) |

Invalid set (9 files in `assets/invalid/`): `unknown.bin`, `imposter.pdf` (PNG bytes), `latin1.txt`, `empty-zip.docx` → 415; `dead.pdf`, `surrogate.docx`, `truncated.docx`, `broken-xml.docx`, `scanned.pdf` → 422.

### Knobs (`.env.load`)

- Scenario/target: `SCENARIO` (`smoke`|`load`), `API_URL`, `API_KEY`.
- Load shape: `STAGES`, `MAX_VUS`.
- Corpus/expectations: `DOCPARSER_LOAD_PROFILES`, `DOCPARSER_LOAD_REQUEST_TIMEOUT` (35 s), `DOCPARSER_LOAD_OVERSIZE_BYTES` (4,194,304 — the smoke raw-body size), thresholds above.
- Parser knobs can also live in this file (the rig boots the parser from it). Raising `UPLOAD_LIMIT_BYTES` flips oversize corpus rows to 200, but the smoke 413 case moves only if `DOCPARSER_LOAD_OVERSIZE_BYTES` is raised above the new limit too.

Full tier contract: [tests/load/README.md](../../tests/load/README.md).

Next: [HTTP API](../reference/http-api.md) · [Configuration](../getting-started/configuration.md).
