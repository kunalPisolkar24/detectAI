# Document Parser Documentation

Welcome to the document-parser documentation. This guide covers how the service takes a document upload and turns it into extracted text — and how to run, configure, test, and observe it.

**The service in one sentence:** a stateless FastAPI service that accepts a PDF, DOCX, or TXT upload and returns its text — nothing more. One request in, one answer out, no storage anywhere.

## New to the Document Parser?

Start here:

1. **[Quick Start](getting-started/quickstart.md)** — run the service locally and make your first request
2. **[Architecture](concepts/architecture.md)** — how one request flows through the components
3. **[HTTP API](reference/http-api.md)** — the contract every caller gets

## Documentation by Topic

### Getting Started

| Document | What You'll Learn | When to Read |
|----------|-------------------|--------------|
| [Quick Start](getting-started/quickstart.md) | Install, configure, run, first request | First run, new machine |
| [Configuration](getting-started/configuration.md) | Config planes, every env key, fail-fast rules | Changing any setting |

### Concepts

| Document | What You'll Learn | When to Read |
|----------|-------------------|--------------|
| [Architecture](concepts/architecture.md) | Component map, request lifecycle, sync runtime model | Understanding the system |
| [Validation](concepts/validation.md) | The admission gate: sniffing, container checks, bounds | Uploads get rejected |
| [Extraction](concepts/extraction.md) | Strategy pipeline, deadline, cleaning, truncation | Wrong/missing text, timeouts |
| [Observability](concepts/observability.md) | The OTel gate, signals, metric inventory | Dashboards or traces look odd |

### Guides

| Guide | What You'll Learn | When to Read |
|-------|-------------------|--------------|
| [Testing](guides/testing.md) | Unit, integration, and load testing with k6 | Verifying changes |
| [Secrets](guides/secrets.md) | How the API key is stored, resolved, and compared | Provisioning or rotating credentials |
| [Infrastructure](guides/infrastructure.md) | Provisioning AWS secrets and config parameters — planes, state, teardown, the seeder identity | First AWS apply, or something there broke |

### Reference

| Document | What You'll Learn | When to Read |
|----------|-------------------|--------------|
| [HTTP API](reference/http-api.md) | Endpoints, request/response shapes, every status code | Writing or debugging a caller |
| [Make Commands](reference/make.md) | Every make target with its purpose and deep-dive doc | Any command-line work |

## The Request Path at a Glance

```mermaid
graph LR
    START(["start"]) --> REQ["multipart upload<br/>+ x-api-key"]

    subgraph PIPE["one request through the pipeline"]
        API["routes + middlewares + handlers<br/>guard · bracket · bounded read · parts"] --> PROC["processing<br/>one service behind the route"]
        PROC --> VAL["validation<br/>magic sniff · bounds"]
        VAL --> EXT["extraction<br/>deadline · strategy · cleaning · cap"]
    end

    REQ --> API
    EXT --> RES["200: text + metadata"] --> END(["end"])
    PIPE -.->|"typed error verdicts<br/>401 · 413 · 415 · 422 · 504"| END
    CFG["config<br/>boot only"] -.->|resolves settings| PIPE
    OBS["observability<br/>signals out"] -.->|instruments| PIPE
```

**Config** is resolved once at boot; **observability** only emits signals around the request path; the key guard and request bracket sit in HTTP middleware.

## Project Structure

```
services/document-parser/
├── app/                    the service
│   ├── main.py             FastAPI app: mounts the versioned router
│   ├── boot/               lifespan + wiring: config, pipeline, shutdown flush
│   ├── api/                pure versioned routes (v1/routes)
│   ├── middlewares/        key guard and request telemetry
│   ├── handlers/           controllers and their helpers
│   ├── processing/         the pipeline behind one service: validation + extraction
│   ├── config/             config planes, typed settings, factories
│   └── observability/      OTel facade: traces, metrics, logs
├── infra/                  .env planes, compose files
├── tests/                  unit + integration + load (k6)
├── specification/          design history for maintainers
└── docs/                   this documentation
```

## Quick Reference

```bash
make install && make env && make run   # local dev with reload
make build && PORT=8000 make up        # docker
make test                              # unit + integration
make load-fixtures && make load-test   # k6 load rig
```

`make help` prints the raw command index; [Make Commands](reference/make.md) is the annotated version.
