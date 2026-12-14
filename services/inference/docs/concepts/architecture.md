# Architecture

Four parts, two seams, and one runtime bundle per model. The code lives under `app/`, with the contract and its generated stubs in `proto/`; inner layers never import the wire or the cloud SDKs.

## The four parts

| Part | Directory | Responsibility |
| --- | --- | --- |
| Config | `app/config/` | resolve one typed `Settings` from dev or prod |
| Models | `app/models/` | pull and verify artifacts, build offline sessions |
| Inference | `app/inference/` | prepare text, score, aggregate — no I/O |
| Serving | `app/boot/serving/grpc.py`, `app/handlers/` | server assembly (boot), RPC handlers + wire mapping + auth (handlers) |

Observability (`app/observability/`) wraps the whole request as a seam; `app/boot/` wires the parts and owns serving until shutdown.

## The two seams

The diagrams below are deliberately small: each answers one question.

**What the outer world touches.** Serving depends on the analysis use case; the use case depends on ports, not on ONNX or Hugging Face.

```mermaid
classDiagram
    class ApiKeyAuthInterceptor
    class InferenceServiceServicer
    class DocumentAnalysis {
        +analyze(text, model_id)
        +stream(text, model_id)
    }
    class Observability {
        <<interface>>
        +annotate_model()
        +track_document()
        +track_batch()
        +record_engine_duration()
    }
    class Engine {
        <<interface>>
        +score(sequences)
        +warmup(length)
    }
    class ModelRuntime

    ApiKeyAuthInterceptor <|.. InferenceServiceServicer : gates every call
    InferenceServiceServicer o--> DocumentAnalysis : the one use case
    DocumentAnalysis o--> ModelRuntime : one per model_id
    ModelRuntime o--> Engine : the scoring port
    DocumentAnalysis ..> Observability : annotate and record
    note for Observability "NullObservability when the OTLP endpoint is unset"
```

**What the boot wires.** `boot.build()` assembles a `Runtime`; `boot.run()` serves it.

```mermaid
classDiagram
    class main {
        <<package>>
    }
    class boot {
        <<package>>
        +run()
        +build()
        +build_server(runtime)
        +serve()
    }
    class handlers {
        <<package>>
        +InferenceServiceServicer
        +detect()
        +analyze_document()
    }
    class Runtime {
        +settings
        +plane
        +analysis
        +close()
    }
    class config {
        <<package>>
        +deployment_flick()
    }
    class models {
        <<package>>
        +ensure_all()
        +load_all()
    }
    main --> boot : delegates the whole boot
    boot --> config : the plane decides the source
    boot --> models : pull, then load
    boot --> Runtime : owns the built service
    boot --> handlers : registers the servicer, binds the port
    note for Runtime "close(): close pools, then drain telemetry"
```

**What a `model_id` resolves to.** One runtime owns its own preprocessor, engine, batch width, and two pools.

```mermaid
classDiagram
    class ModelRuntime {
        +key
        +batch_size
        +max_inflight
        +provider
        +close()
    }
    class DocumentPreprocessor {
        +prepare(text)
        +split(text, encoding)
    }
    class Engine {
        <<interface>>
        +score(sequences)
    }
    class ThreadPoolExecutor {
        <<package>>
        preparation
        engine
    }
    ModelRuntime o--> DocumentPreprocessor : one
    ModelRuntime o--> Engine : one
    ModelRuntime o--> ThreadPoolExecutor : two pools
    note for ModelRuntime "preparation and inference want opposite things from one pool"
```

## Boot sequence

A boot that cannot configure, pull, load, or warm a model dies before the port is bound.

```mermaid
sequenceDiagram
    autonumber
    participant M as main
    participant C as config
    participant B as boot
    participant H as hub/store
    participant S as handlers

    M->>B: run()
    B->>C: resolve plane + Settings
    alt bad plane, key, or pin
        C--xB: ConfigError — boot dies
    end
    B->>B: build observability
    B->>B: ensure_model_artifacts
    B->>H: locate offline, pull misses in parallel
    alt artifact missing or wrong revision
        H--xB: typed ArtifactError — boot dies
    end
    B->>B: load, build, warm, assemble Runtime
    alt provider not effective or session cannot score
        B--xM: typed error — boot dies
    end
    B->>S: build_server(runtime), then serve until signal
    S-->>B: SIGTERM/SIGINT — drain and return
```

## Where things live

- `app/main.py` — the process entry point.
- `app/boot/run.py` — the sequence above: build, serve, close.
- `app/boot/assembly/wiring.py` — one `build()` over the fail-closed stages.
- `app/boot/assembly/runtime.py` — the built service and its teardown order.
- `app/boot/serving/grpc.py` — server assembly, registration, and the port bind.
- `app/boot/serving/lifecycle.py` — stop signals, health transition, graceful drain.
- `app/handlers/inference/` — the InferenceService servicer, primitive RPC handlers, wire mapper, and error mapping.
- `app/handlers/interceptors/` — the auth interceptor.
- `app/inference/analysis.py` — the use case behind both RPCs.
- `proto/inference/inference_service.proto` — the contract; `make proto` generates its stubs beside it.

## Next

- **[Request flow](request-flow.md)** — what happens to one call.
- **[Analysis pipeline](pipeline.md)** — what happens to one document.
- **[Design: runtime model](../../specification/design.md)** — why these seams.
