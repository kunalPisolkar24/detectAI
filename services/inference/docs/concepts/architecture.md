# Architecture

Four parts, two seams, one runtime bundle per model. Code under `app/`; contract and generated stubs under `proto/`. Inner layers never import the wire or the cloud SDKs.

## The four parts

| Part | Directory | Responsibility |
| --- | --- | --- |
| Config | `app/config/` | resolve one typed `Settings` from the dev or prod plane |
| Models | `app/models/` | pull and verify artifacts; build offline sessions and tokenizers |
| Inference | `app/inference/` | prepare text, score chunks, aggregate a verdict |
| Serving | `app/boot/serving/grpc.py`, `app/handlers/` | server assembly and port bind (boot); RPC handlers, wire mapping, auth (handlers) |

`app/observability/` is a seam around the whole request path. `app/boot/` wires the parts and owns serving until shutdown.

## The seams

**Outer dependencies.** Serving calls the analysis use case; the use case codes against ports (small interfaces), not ONNX or Hugging Face directly.

```mermaid
classDiagram
    class ApiKeyAuthInterceptor
    class InferenceServiceServicer {
        +Detect(request, context)
        +AnalyzeDocument(request, context)
    }
    class DocumentAnalysis {
        +analyze(text, model_id)
        +stream(text, model_id)
    }
    class Observability {
        <<interface>>
        +annotate_model(input)
        +mark_failed(reason)
        +track_document()
        +track_batch(input)
        +record_engine_duration(input)
        +shutdown()
    }
    class Engine {
        <<interface>>
        +score(sequences)
        +warmup(length)
    }
    class ModelRuntime

    ApiKeyAuthInterceptor --> InferenceServiceServicer : wraps every call; rejects bad keys first
    InferenceServiceServicer o--> DocumentAnalysis : the one use case
    DocumentAnalysis o--> ModelRuntime : one per model_id
    ModelRuntime o--> Engine : the scoring port
    DocumentAnalysis ..> Observability : annotate and record
    note for Observability "NullObservability when the OTLP endpoint is unset"
```

**Boot wiring.** `app/boot/assembly/wiring.py::build()` assembles a `Runtime`; `app/boot/run.py::run()` serves it.

```mermaid
classDiagram
    class main {
        <<package app.main>>
    }
    class boot {
        <<package app.boot>>
        +run()
        +build()
        +build_server(runtime)
        +serve(input)
    }
    class handlers {
        <<package app.handlers>>
        +InferenceServiceServicer
        +detect()
        +analyze_document()
    }
    class Runtime {
        +settings
        +plane
        +analysis
        +wiring
        +runtimes
        +close()
    }
    class config {
        <<package app.config>>
        +deployment_flick()
    }
    class models {
        <<package app.models>>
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

**One `model_id`, one bundle.** Each runtime owns its preprocessor, engine, batch width, admission permit, and two thread pools.

```mermaid
classDiagram
    class ModelRuntime {
        +key
        +batch_size
        +max_inflight
        +revision
        +providers
        +provider
        +close()
    }
    class DocumentPreprocessor {
        +prepare(text)
        +split(text, encoding)
        +window_tokens
    }
    class Engine {
        <<interface>>
        +score(sequences)
        +warmup(length)
    }
    class ThreadPoolExecutor {
        <<package>>
        preparation_executor
        engine_executor
    }
    ModelRuntime o--> DocumentPreprocessor : one
    ModelRuntime o--> Engine : one
    ModelRuntime o--> ThreadPoolExecutor : two pools
    note for ModelRuntime "preparation and engine work run on separate pools"
```

## Boot sequence

Config, pull, load, and warmup all finish before the port binds; any failure exits without serving.

```mermaid
sequenceDiagram
    autonumber
    participant M as main
    participant B as boot (assembly)
    participant C as config
    participant H as hub/store
    participant L as loader
    participant V as serving lifecycle

    M->>B: run() → build()
    B->>C: resolve plane + Settings
    alt bad plane, key, or pin
        C--xB: ConfigError — boot dies
    end
    B->>B: build observability
    B->>H: ensure_all — locate offline, pull misses in parallel
    alt artifact missing, wrong revision, or permanent pull fault
        H--xB: typed artifact error — boot dies
    end
    B->>L: load_all — offline session + tokenizer, provider check
    B->>B: build runtimes, warm engines, assemble Runtime
    alt provider not effective or session cannot score
        B--xM: typed error — boot dies
    end
    B->>V: build_server(runtime), then serve until signal
    V-->>B: SIGTERM/SIGINT — drain, return
    B->>B: close runtimes, drain telemetry
```

## Where things live

- `app/main.py` — process entry point; installs the blank-identity JSON logger, then calls `app.boot.run()`.
- `app/boot/run.py` — build, serve, close.
- `app/boot/assembly/wiring.py` — `build()`: resolve, pull, load, warm, assemble. Failures close whatever was built.
- `app/boot/assembly/types.py` — `Runtime` and its teardown order.
- `app/boot/serving/grpc.py` — server assembly, registration, port bind.
- `app/boot/serving/lifecycle.py` — stop signals, health transition, graceful drain.
- `app/handlers/inference/` — servicer, RPC handler functions, wire mapper, error mapping.
- `app/handlers/interceptors/` — `x-api-key` auth interceptor.
- `app/inference/service.py` — `DocumentAnalysis`, the use case behind both RPCs.
- `proto/inference/inference_service.proto` — the contract; `make proto` generates its stubs beside it.

## Next

- **[Request flow](request-flow.md)** — one call, gate by gate.
- **[Analysis pipeline](pipeline.md)** — one document, step by step.
- **[Design: runtime model](../../specification/design.md)** — why these seams.
