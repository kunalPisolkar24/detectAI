# Quick Start

## 1. Install and create the env file

```sh
make install   # poetry install
make env       # create infra/environments/.env from the template if missing
```

Then edit `infra/environments/.env`:

- `API_KEY` — must be at least 16 characters. The template value qualifies; replace it for anything real.
- Delete the `FLARE_MODEL_REPO` / `FLARE_MODEL_REVISION` and `SPARK_MODEL_REPO` / `SPARK_MODEL_REVISION` lines. The template carries placeholder repos and revisions that do not exist on the hub; without those lines the service uses the built-in pinned defaults from `app/config/constants.py`. (Present-but-blank also fails: a revision must be a full 40-character git SHA.)
- Optional locally: delete the `OTEL_EXPORTER_OTLP_ENDPOINT` and `NEW_RELIC_LICENSE_KEY` lines. With the endpoint unset the service installs no telemetry at all. See [Configuration](configuration.md).

## 2. Boot

```sh
make run       # poetry run python -m app.main
```

No export needed: the dev plane reads `infra/environments/.env` by default (process-environment variables still win over the file). `DOTENV_PATH` overrides the file path if you keep the env file elsewhere. Details in [Configuration](configuration.md).

Boot is fail-closed: config, model pull, load, and warmup finish before the server listens. On a cold cache the first boot downloads the artifacts, so it is not instant. Logs report the resolved plane (`dev` or `prod`), the loaded models with batch widths, and each warmup duration.

The server binds `GRPC_PORT`, default `50051`.

## 3. Check health

```sh
grpcurl -plaintext localhost:50051 grpc.health.v1.Health/Check
```

`''` and `inference.v1.InferenceService` report `SERVING`; any other service name reports `NOT_FOUND`. Health is open — no key needed.

## 4. One unary verdict

Export the key for your shell (server already read it from the env file in step 2):

```sh
set -a; . infra/environments/.env; set +a
```

```sh
grpcurl -plaintext \
  -H "x-api-key: $API_KEY" \
  -d '{"text":"The report was drafted by a language model.","model_id":"spark"}' \
  localhost:50051 inference.v1.InferenceService/Detect
```

The answer carries `ai_confidence` and `human_confidence` as 0–100 percentages, the `is_ai_generated` flag, and one `highlight_spans` entry per scored region (character offsets into the submitted text). Empty `model_id` selects `spark`.

## 5. One streamed analysis

```sh
grpcurl -plaintext \
  -H "x-api-key: $API_KEY" \
  -d '{"text":"A longer document goes here.","model_id":"spark"}' \
  localhost:50051 inference.v1.InferenceService/AnalyzeDocument
```

Events, in order: `started` (`total_chars`, `total_chunks`), coalesced `progress` (`processed_chunks`, `total_chunks` — about one per twentieth of the document, the last always sent), then `result` with the same `DetectionResult` shape as `Detect`.

## 6. Explore the schema (dev only)

Dev registers gRPC reflection (`grpc.reflection.v1alpha.ServerReflection`, open like health), so clients can load the contract from the server:

```sh
grpcurl -plaintext localhost:50051 list
grpcurl -plaintext localhost:50051 describe inference.v1.DetectRequest
```

Prod registers no reflection. Generate local stubs any time with `make proto`.

## Next

- **[Configuration](configuration.md)** — every knob and the dev/prod planes.
- **[Architecture](../concepts/architecture.md)** — what the boot wired.
- **[RPC API](../reference/rpc-api.md)** — the full wire contract.
