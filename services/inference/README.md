# Inference

Stateless gRPC service: submitted text in, AI-vs-human verdict out — one answer (`Detect`, unary) or a streamed document analysis (`AnalyzeDocument`, server-streaming). No database, no queue, no session state; each request is self-contained.

Boot resolves config, pulls enabled models (ONNX = the model file format) at pinned revisions, loads them offline, and warms them up — all before the port binds. A boot failure at any step kills the process.

## Run

```sh
make install   # poetry install
make env       # create infra/environments/.env from the template if missing
make run       # poetry run python -m app.main
```

Server port: `GRPC_PORT` (default `50051`). First boot on a cold cache downloads the model artifacts.

Full steps, including the template edits a first boot needs: [Quick Start](docs/getting-started/quickstart.md).

Health (no key needed):

```sh
grpcurl -plaintext localhost:50051 grpc.health.v1.Health/Check
```

`Check` returns `SERVING` for `''` and `inference.v1.InferenceService`, `NOT_FOUND` for any other service name. Dev also registers reflection (`grpc.reflection.v1alpha.ServerReflection`, open like health):

```sh
grpcurl -plaintext localhost:50051 list
```

## Documentation

| Document | Contents |
| --- | --- |
| [Quick Start](docs/getting-started/quickstart.md) | boot, health check, first calls, reflection |
| [Configuration](docs/getting-started/configuration.md) | every env key, dev/prod planes, numeric bounds |
| [Architecture](docs/concepts/architecture.md) | parts, seams, boot wiring, per-model runtimes |
| [Request flow](docs/concepts/request-flow.md) | auth, admission, streaming, errors, draining |
| [Analysis pipeline](docs/concepts/pipeline.md) | tokenize once, aligned cuts, scoring, aggregation |
| [Models and artifacts](docs/concepts/models.md) | pull, revision check, load, warmup, CPU/GPU |
| [Observability](docs/concepts/observability.md) | traces, metrics, logs, shutdown |
| [Testing](docs/guides/testing.md) | unit, integration, load suites |
| [Secrets](docs/guides/secrets.md) | Orbit-seeded config planes |
| [RPC API](docs/reference/rpc-api.md) | contract fields, stream events, error codes |
| [Make targets](docs/reference/make.md) | every Makefile target |

Design record: [specification/](specification/README.md). Load rig manual: [tests/load/README.md](tests/load/README.md).

## Request path

```mermaid
graph LR
    START(["start: a gRPC call"]) --> AUTH{"x-api-key valid?<br/>(health, dev reflection open)"}
    AUTH -->|"no"| DENY["UNAUTHENTICATED"] --> END(["end: denied"])
    AUTH -->|"yes"| MODEL{"model served here?"}
    MODEL -->|"no"| BAD1["INVALID_ARGUMENT"] --> END
    MODEL -->|"yes"| ADMIT{"permit free, not draining?"}
    ADMIT -->|"no"| SHED["RESOURCE_EXHAUSTED"] --> END
    ADMIT -->|"yes"| PREP["prepare: admission check, tokenize once, cut"]
    PREP -->|"blank / over-limit"| BAD2["INVALID_ARGUMENT"] --> END
    PREP --> SCORE["score chunks in batches"]
    SCORE --> AGG["aggregate, render the verdict"]
    AGG --> OK(["end: DetectionResult, or the event stream"])
```

Config resolves once at boot. Observability only observes the other parts; neither serves a request directly.

## Project structure

```
services/inference/
  app/                  live code
    main.py             process entry point
    boot/               run glue; assembly/ (build), serving/ (gRPC server, lifecycle)
    handlers/           gRPC servicer, wire mapper, error mapping, auth interceptor
    config/             typed Settings, dev/prod planes
    inference/          analysis use case, preprocessing, engine, aggregation
    models/             artifact pull and load
    observability/      OpenTelemetry seam, exporters, instruments
  proto/                inference.v1 contract and generated stubs
  infra/                Compose stacks and env templates
  mk/                   Makefile fragments
  tests/                unit, integration, and k6 load suites
  specification/        design record
  docs/                 these docs, except this README
```

## Quick reference

| Fact | Value |
| --- | --- |
| Port | `50051` (`GRPC_PORT`) |
| Contract | `inference.v1.InferenceService`, `proto/inference/inference_service.proto` |
| Methods | `Detect` (unary), `AnalyzeDocument` (server-streaming) |
| Auth | `x-api-key` metadata matching `API_KEY`; health and dev reflection open |
| Models | `spark` (default), `flare`; `ENABLED_MODELS` chooses per process |
| Confidence | 0–100 percentages on the wire |
| Text bound | `1,000,000` characters (`MAX_TEXT_CHARS`), rejected never truncated |

Tests: `make test-unit`, `make test-integration`, `make test-cov` (95% gate).
