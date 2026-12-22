# Running: local and Docker decisions

Use this file to run the service and to diagnose a refused boot. Run every command from `services/inference/`.

## Local loop

- `make install` installs Poetry dependencies.
- `make env` creates `infra/environments/.env` from `infra/environments/.env.example` when the file is missing. `make env` never overwrites an existing file.
- Set a real `API_KEY` of at least 16 characters where the running plane reads it. Read [config](config.md) for the dev-plane path rule before debugging a missing key.
- `make run` starts `python -m app.main`. The server binds the configured gRPC port, default 50051.
- Restart after every env edit. Config resolves once per boot.
- An exported environment variable wins over the env file in the dev plane. Test the file value with the variable unset.
- Treat `.env.example` values as template values, not as code defaults. Example batch sizes and the example wired OTLP endpoint differ from the defaults in [config](config.md). An example-copy boot runs with example values.

## First requests

- Health `Check` for the empty service name returns `SERVING` with no API key after boot.
- A cold first boot pulls model artifacts before serving. Allow the pull and load time before judging a missing port.
- One unary verdict:

```sh
grpcurl -plaintext \
  -H "x-api-key: $API_KEY" \
  -d '{"text":"The report was drafted by a language model.","model_id":"spark"}' \
  localhost:50051 inference.v1.InferenceService/Detect
```

- One streamed analysis. The stream returns started, progress, and result events:

```sh
grpcurl -plaintext \
  -H "x-api-key: $API_KEY" \
  -d '{"text":"A longer document goes here.","model_id":"spark"}' \
  localhost:50051 inference.v1.InferenceService/AnalyzeDocument
```

## Docker

- `IMAGE=cpu` is the default. `IMAGE=gpu` selects the GPU target. Any other `IMAGE` value fails make immediately.
- `make build` builds image `detectai-inference:<target>`. The GPU build swaps in `onnxruntime-gpu` and asserts CUDA provider availability at image build time.
- `make up` runs compose with the selected overlay. Compose maps host port 50051 to container port 50051. The mapping is fixed in `infra/compose/compose.yml`; a changed `GRPC_PORT` does not move the host mapping.
- Compose sets container `MODEL_CACHE_DIR` to `/models` and mounts the repo `models/` directory there. Pulls survive container restarts on that mount.
- Compose sets a 130-second stop grace period. The server drain grace is 120 seconds. The container grace covers the server drain plus shutdown work.
- `infra/compose/compose.ci.yml` overrides the image name and sets `pull_policy: never`.
- `make down` stops the selected compose stack.
- The image runs as uid 1000. Container config enters through the compose env file and process environment, never through a baked `.env` file.

## Proto codegen

- `make proto` generates Python stubs and type stubs into `proto/inference/`. The target then rewrites the generated package import to a relative import.
- `_pb2.py` and `_pb2_grpc.py` files are generated and gitignored. The `.pyi` files are tracked.
- The Docker build regenerates the Python stubs in the image. The image build applies the same relative-import rewrite.
- A missing-stub import error before serving means codegen has not run. Run `make proto` outside a container. Build the image inside Docker.

## Refused boots

| Boot refusal | Cause | Fix |
|---|---|---|
| Settings validation error on `api_key` | `API_KEY` missing or under 16 characters in the resolved plane | Set a real value in the plane the process reads; restart |
| Settings validation error on a model revision | Revision is not a full 40-character lowercase hex SHA | Set the pinned revision from `app/config/constants.py`; restart |
| Settings validation error on `enabled_models` | Empty value, or a name outside the canonical model keys | Name one or more canonical keys; restart |
| Settings validation error on `inference_providers` | Empty value, or a name outside the allowed provider set | Name allowed providers in preference order; restart |
| Settings validation error on chunk overlap | Overlap is not below the chunk token limit | Lower `CHUNK_TOKEN_OVERLAP` below `CHUNK_TOKEN_LIMIT`; restart |
| Settings validation error on the OTel gate | Endpoint set, license key missing or under 16 characters | Set `NEW_RELIC_LICENSE_KEY`, or unset the endpoint for a null boot |
| `ConfigFetchError` naming `AWS_REGION` | Prod plane selected without `AWS_REGION` in the process environment | Set `AWS_REGION` in the process environment; restart |
| `DotEnvError` naming a path | Explicit dotenv path missing or not a file | Create the file or correct `DOTENV_PATH`; restart |
| `ConfigError` naming overlapping keys | One key seeded in both the secrets blob and SSM | Remove the duplicate seed; re-apply the plane through Orbit; restart |
| `ModelLoadError` naming a provider | A requested provider is not effective on the loaded session | Fix `INFERENCE_PROVIDERS` for the host hardware; restart |
| `ModelLoadError` naming the ceiling | Configured ceiling exceeds the artifact declared length | Lower the per-model ceiling to the declared length; restart |
| Runtime error naming the port | Port bind returned zero | Free the configured port or change `GRPC_PORT`; restart |

## Configuration locations

| Target | File |
|---|---|
| Local app | process environment, then `DOTENV_PATH`, then the code-default dotenv path in [config](config.md) |
| Docker app | `infra/environments/.env` through compose `env_file`, plus compose `environment` overrides |
| Load rig and e2e rig | `infra/environments/.env.load`, from `.env.load.example` |
| AWS secrets stack | `infra/environments/.env`, consumed via Orbit and the `iac-config` skill |

[Back to the briefing](../SKILL.md)
