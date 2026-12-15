# Models and Artifacts

Two models are pinned by git SHA in `app/config/constants.py`. A process pulls, loads, and warms only the models in `ENABLED_MODELS` (default: `spark` alone) — one model per process is what makes one-model-per-GPU-card deployments expressible. Any failure in pull, load, or warmup kills the boot before the port binds.

## Which models run

| Key | Artifact dir | Default repo |
| --- | --- | --- |
| `spark` | `onnx/fp16` | `kpisolkar24/detect-ai-spark` |
| `flare` | `onnx/fp32` | `kpisolkar24/detect-ai-flare` |

Repo, revision SHA, artifact dir, batch size, and sequence ceiling are per-model settings (`FLARE_*` / `SPARK_*` env keys); see [Configuration](../getting-started/configuration.md). An unknown or unserved `model_id` on a call answers `INVALID_ARGUMENT`.

## Pull → verify → load → warm

```mermaid
sequenceDiagram
    autonumber
    participant B as boot
    participant M as ModelArtifactManager
    participant S as HuggingFaceStore
    participant L as OnnxModelLoader
    participant R as ModelRuntime

    B->>M: ensure_all(enabled specs)
    loop each enabled model
        M->>S: locate offline at the pinned revision
        alt cached and revision matches
            S-->>M: local artifact dir
        else missing or other revision
            M->>S: pull misses in parallel (per file: up to 3 attempts on transient faults)
            S-->>M: local artifact dir
        end
    end
    B->>L: load_all(artifacts)
    L->>L: offline session + tokenizer, ceiling cross-check, provider check
    B->>R: build one runtime per model
    B->>R: warmup — cheap probe (8 pad tokens), then the production shape
    R-->>B: ready to serve
```

## The revision check

The hub cache can hand back a file from another commit. Every cached file's recorded commit hash must equal the pinned SHA, so a cache volume that outlived a revision bump re-pulls instead of silently serving the old build. A mismatch is treated as a miss, not an error.

```mermaid
graph LR
    START(["start: locate one spec"]) --> C{"every file cached<br/>at the pinned commit?"}
    C -->|"yes"| DIR(["end: local artifact dir"])
    C -->|"no"| PULL["pull the spec's files<br/>(transient faults: 3 attempts)"]
    PULL -->|"permanent fault"| FAIL["ArtifactPullError"]
    FAIL --> END(["end: boot aborted"])
    PULL -->|"success"| DIR
```

Pulls for missing models run in parallel on daemonic (background, process-exiting) threads; the first failure aborts the boot without waiting for a sibling download.

## On disk

Under `MODEL_CACHE_DIR` (default `./models`; Docker images use `/models`):

```
MODEL_CACHE_DIR/
  spark/
    onnx/fp16/   config.json, model.onnx, model.onnx.data,
                 tokenizer.json, tokenizer_config.json, special_tokens_map.json
  flare/
    onnx/fp32/   model.onnx, model.onnx.data,
                 tokenizer.json, tokenizer_config.json, special_tokens_map.json
```

(File sets are pinned per model in `app/models/pulling/constants.py`.) Sessions and tokenizers are built strictly from these local files (`local_files_only=True`) — after the pull, the loader never contacts the hub. Mount a volume at `MODEL_CACHE_DIR` to keep restarts cheap.

## Provider verification

`INFERENCE_PROVIDERS` is an ordered preference list. After building each session, the loader checks that every requested provider appears in the session's effective providers. A silent fallback to CPU fails the boot instead of looking healthy in dashboards. The check is by presence, not equality, because ONNX Runtime appends `CPUExecutionProvider` as a fallback tail. The configured sequence ceiling is also cross-checked: it must not exceed the length the artifact declares in `tokenizer_config.json` (when it declares one).

## CPU and GPU

| | CPU image (default) | GPU image |
| --- | --- | --- |
| Build target | `cpu` | `gpu` |
| Runtime package | `onnxruntime` | `onnxruntime-gpu` |
| Providers | `CPUExecutionProvider` | `CUDAExecutionProvider,CPUExecutionProvider` (from `compose.gpu.yml`) |
| Device reservation | none | NVIDIA device (`count: all`) requested by Compose |

`make build IMAGE=gpu` and `make up IMAGE=gpu` select the GPU target and Compose overlay. If the requested device is unavailable, boot fails at provider verification — it does not quietly degrade to CPU.

## Next

- **[Configuration](../getting-started/configuration.md)** — every model knob.
- **[Analysis pipeline](pipeline.md)** — how the loaded session is used.
- **[Design: models](../../specification/models.md)** — the decisions and their rationale.
