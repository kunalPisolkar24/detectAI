# Architecture: placement and boot decisions

Use this file to decide where new code belongs and what boot must do. Read the code for the current file inventory.

## Placement rules

- Put servicer, wire mapping, and error-to-status translation under `app/handlers/`. Handlers translate primitives and domain results. Handlers contain no scoring logic.
- Put the analysis use case under `app/inference/`. Put preparation under `app/inference/preprocessing/`. Put the engine port and its adapter under `app/inference/engine/`. Put aggregation under `app/inference/postprocessing/`.
- Put artifact pull under `app/models/pulling/` and artifact load under `app/models/loading/`.
- Put config planes and `Settings` under `app/config/`. Put the telemetry seam and adapters under `app/observability/`.
- Put boot composition under `app/boot/assembly/`. Put server construction and serving lifecycle under `app/boot/serving/`.

## Dependency direction

- `app/handlers/` depends on the `DocumentAnalyzer` contract in `app/inference/interfaces.py`. Handlers must not depend on `DocumentAnalysis`.
- `app/inference/` depends on inward ports: tokenizer, engine, observability. Only adapters import ONNX Runtime, Hugging Face, AWS, or OpenTelemetry vendor code.
- Only `app/models/loading/adapters/onnx.py` imports `onnxruntime` and `transformers` for loading. Only `app/models/pulling/adapters/huggingface.py` imports the hub client. Only `app/observability/` imports OpenTelemetry SDK modules.
- Config and observability serve boot. Config resolves values. Observability records outcomes. Neither layer calls the handlers.

## Boot sequence

`app/boot/assembly/wiring.py` performs these steps in this order:

1. Read the deployment flick from `ENV_TYPE` in the process environment.
2. Resolve `Settings` once from the selected config plane. Re-configure the JSON logger with `settings.log_level` and the service/version/environment identity.
3. Build observability from `settings` and the flick.
4. Pull every enabled model artifact. Load every pulled model.
5. Build one runtime per loaded model, in sorted key order.
6. Warm every runtime. Warmup must pass before the port binds.
7. Construct `DocumentAnalysis` over the runtimes, the threshold, and the observability seam.
8. Build the gRPC server and bind the port. Serve.

`app/boot/run.py` owns the process shape: build the runtime, build the server, serve, then close the runtime in a `finally` block.

Do not move step 2 into a request handler. Do not re-resolve settings per request. Do not bind the port before step 6 passes.

## Wiring rule

`app/boot/assembly/wiring.py` is the only production site that converts `Settings` fields into build inputs. Change a knob in `Settings`. Map the knob in `app/boot/assembly/wiring.py`. Pass the knob into the owning grouped input. Do not read `Settings` inside preprocessing, the engine, or aggregation.

## Failure cleanup rule

Cleanup covers failures after `build_observability_service` returns. A failure inside the observability build has no cleanup path.

- On a later build failure, `wiring.py` closes the runtimes built so far, drains observability, then re-raises.
- The close path shuts runtime pools in sorted key order, logs shutdown completion, then shuts observability down. The log line precedes the drain so the line rides the flush out.

## State rule

`Runtime` in `app/boot/assembly/types.py` owns `settings`, `plane`, `analysis`, observability wiring, and per-model runtimes until shutdown. Build the analysis service once. Handlers receive the analysis contract through `InferenceServiceDependencies`.

## Precedence on conflict

Code wins. `docs/` explains current behaviour. `specification/` records past decisions. Report a code-versus-docs conflict; do not silently rewrite code to match a stale doc.

[Back to the briefing](../SKILL.md)
