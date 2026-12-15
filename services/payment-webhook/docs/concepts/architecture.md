# Architecture

One Paddle delivery in, one SQS message out — or a typed refusal. Start with [Quick Start](../getting-started/quickstart.md) if nothing is running.

## What this service is

Stateless webhook gateway. Paddle signs a delivery; the service verifies it and forwards the body byte-for-byte to SQS. No database, cache, or connection state. Scale = more instances.

## Module map

```text
internal/
├── app/boot/        composition root: config → publisher → observability → router → serve
├── app/server/      serve until SIGINT/SIGTERM, drain in-flight requests
├── router/          gin engine, /api/v1 group, read-bound clamp
├── handlers/
│   ├── paddle/      bounded read, verify, envelope gate, one publish, response rows (200/400/401/413/422/500/503)
│   └── probes/      GET /health, GET /ready
├── platform/
│   ├── validator/   ReadBounded · Paddle HMAC verifier · CheckEnvelope
│   ├── events/      ParseEvent — the one metadata parse envelope and shaping share
│   ├── queue/       Shape + group ladder · publish budget · SQS adapter
│   └── observability/  Telemetry seam; otel/ = wired build, adapters/ = signal providers
└── config/          typed Config + Resolve · dev/prod planes · fail-fast (adapters/, factories/, planes/)
```

Dependencies point inward: the handler faces `queue.Service` and `Telemetry` only — never queue internals or AWS SDK types. Nothing in `queue` knows HTTP.

## The two seams

```mermaid
classDiagram
    class Queue {
        <<interface>>
        +Publish(ctx, message)
    }
    class Service {
        -queue: Queue
        -budget: Duration
        +Publish(ctx, body)
        +Budget()
    }
    class SQSAdapter {
        -client
        -url: string
        +Publish(ctx, message)
    }
    class Telemetry {
        <<interface>>
        +TrackProcessing(ctx, eventType, eventID)
        +RecordBodyError(reason)
        +RecordInvalidSignature()
        +RecordEnvelopeRejection(reason)
        +RecordEnvelopeAdvisory(reason)
        +RecordReceived(eventType)
        +RecordUnknownEventType()
        +RecordPublish(eventType, status, duration)
        +Shutdown(ctx)
    }
    class TelemetryService
    class NullTelemetry
    Queue <|.. SQSAdapter
    Telemetry <|.. TelemetryService : the wired boot
    Telemetry <|.. NullTelemetry : the disabled boot
    Service o--> Queue : the one transport
    note for Service "the handler faces Service, never Queue - Shape and the budget live inside Publish"
    note for Queue "one fake in the unit matrix - SendMessage over an injected structurally-satisfied client"
    note for Telemetry "no OTel import crosses this file - reasons ride three frozen vocabularies, listed in observability"
    note for TelemetryService "instrument fields built once off the adapters - its full shape is in observability"
    note for NullTelemetry "the disabled boot on an unset endpoint - every call a no-op, one code path everywhere"
```

## One delivery

```mermaid
sequenceDiagram
    autonumber
    participant P as Paddle
    participant H as the paddle handler
    participant V as validator
    participant Q as queue service
    participant S as SQS

    P->>H: POST /api/v1/webhook/paddle<br/>Paddle-Signature: ts=…, h1=…
    H->>V: ReadBounded — up to the bound + 1 byte
    V-->>H: the bytes, or a typed verdict
    H-->>P: 413 / 400 on a read verdict
    H->>V: Verify(header, body) — HMAC, ±5 min
    H-->>P: 401 on any failure class
    H->>V: CheckEnvelope — the four core fields
    H-->>P: 422 naming the missing fields
    H->>Q: Publish(body) — one publish budget (5 s default)
    Q->>S: SendMessage — dedup id, group key, attributes
    S-->>Q: accepted
    H-->>P: 200 {"status":"queued"}
```

Every delivery takes this path. No second lane for known event types or small bodies.

- Caller contract → [HTTP reference](../reference/http-api.md)
- Admission rules → [Validation](validation.md)
- Queue contract → [Delivery](delivery.md)
- Boot config → [Configuration](../getting-started/configuration.md)
- Signals → [Observability](observability.md)

## Boot wiring

`internal/app/boot.Run` composes in one straight line, before anything serves: flick → `config.Load` → SQS publisher (`NewPublisher`) → observability → `router.New` (which composes the paddle handler) → `server.Run`. Config, publisher, and telemetry exist before the first request and are never re-resolved.

```mermaid
classDiagram
    class main {
        <<package>>
        +main()
    }
    class boot {
        <<package>>
        +Run()
        +NewPublisher(cfg)
    }
    class config {
        <<package>>
        +Load()
        +DeploymentFlick()
    }
    class queue {
        <<package>>
        +NewService(queue, budget)
        +NewSQSAdapter(client, url)
    }
    class observability {
        <<package>>
        +Boot(cfg, flick)
        +Wire(engine)
    }
    class router {
        <<package>>
        +New(deps)
    }
    class paddle {
        <<package>>
        +New(deps)
        +Handle(c)
    }
    class server {
        <<package>>
        +Run(server, drain)
    }
    main --> boot : Run
    boot --> config : Load names the Config
    boot --> queue : NewPublisher binds the SQS transport
    boot --> observability : Boot, null or wired
    boot --> router : New with the bound Config, publisher and seam
    boot --> server : Run until a signal
    observability ..> router : Wire joins otelgin on the engine
    router --> paddle : the one face, composed
    note for observability "Wire type-switches on an unexported instrumenter - the null boot installs nothing, the engine stays identical"
    note for router "the read bound is clamped here - min of the env bound and the 256 KiB SQS ceiling"
```

## Runtime model

Sequential per request: read → verify → gate → parse → enqueue → answer. No executor, worker pool, or app-side queue anywhere; concurrency is instances (containers/Lambda), never in-process.

- **Publish budget** (`PUBLISH_BUDGET`, 5 s default): `context.WithTimeout` bounds the one `SendMessage`. Expiry → 503 with `Retry-After` = budget ceil. If SQS accepted before the deadline, the dedup id makes the ambiguity harmless ([Delivery](delivery.md)).
- **Probes check nothing.** `/health` and `/ready` always answer 200 once the process serves HTTP; boot validation (config, credentials, queue URL) already passed or the process never started. There is no broker connection to poll.

## Boot and shutdown

```mermaid
graph LR
    START(["start: cmd/api"]) --> FLICK["resolve the plane flick"]
    FLICK --> LOAD["config.Load — the typed Config"]
    LOAD --> FAIL["boot fails fast:<br/>named ConfigError"]
    LOAD --> BIND["bind the SQS publisher<br/>boot observability"]
    BIND --> SERVE["router serves :PORT"]
    SERVE --> SIG["SIGINT/SIGTERM"]
    SIG --> DRAIN["stop accepting, drain<br/>in-flight within DRAIN_TIMEOUT<br/>(never under budget + slack)"]
    DRAIN --> EXIT(["end: exit with<br/>the drain logged"])
    FAIL --> EXIT
```

Shutdown then drains observability (15 s boot budget; see [Observability](observability.md)).

## Deployment target: Lambda behind API Gateway

The Dockerfile copies the Lambda Web Adapter into the same image compose runs; inert outside Lambda (`AWS_LWA_PORT=8080`, readiness path `/api/v1/ready`). Target settings from the [specification](../../specification/requirements.md):

| Knob | Value | Why |
|------|-------|-----|
| Memory | 512 MB | HMAC over ≤ 256 KiB plus one `SendMessage` |
| Function timeout | 10 s | Above the 5 s budget, so the shaped 503 beats an opaque platform timeout |
| API GW integration timeout | ≤ 29 s | Above both |

## Probes

| Path | Answer |
|------|--------|
| `GET /api/v1/health` | 200 `{"status":"ok"}` |
| `GET /api/v1/ready` | 200 `{"status":"ready"}` |

Open endpoints (no signature), identical in every runtime. Lambda has no probes — the platform owns availability; they stay for local parity.
