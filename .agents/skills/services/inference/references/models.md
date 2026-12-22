# Models: pull, load, and warmup decisions

Use this file when boot fails on artifacts, when a served build looks stale, or when a provider silently disappears. The pin lives in `app/config/constants.py`: repo, revision, and directory per model. Change the pin there. Change the file set in `app/models/pulling/constants.py`.

## Served set

- `enabled_models` in `Settings` decides the spec list. `ModelSpecs.from_settings` builds one spec per enabled model, in canonical `MODEL_KEYS` order.
- A disabled model is not pulled, not loaded, and not warmed. A request naming a disabled model fails as an unknown model.
- Spec files must live under the model artifact directory. `ModelSpec` validation refuses an empty file list and a file outside the directory.

## Locate before pull

- The pull manager probes every spec offline first. A located spec skips the pull.
- `HuggingFaceStore.locate` verifies every spec file, not one file. Each file must carry download metadata.
- A file with no metadata is a miss. A file whose recorded commit differs from the pinned revision is a miss.
- A miss on any file pulls the spec. A volume from an older revision never serves under a new pin.

## Pull execution

- Misses pull in parallel, one worker thread per missing model. Workers are daemon threads.
- The first worker failure aborts the boot. The manager stops joining siblings on the abort event, polling every 0.1 seconds.
- An abandoned pull leaves an incomplete file. The next boot re-fetches the file.
- Files within one model pull sequentially. The store creates the cache root before the first download.
- The store resolves the cache root to an absolute path at construction. A later working-directory change moves no artifact.
- Hub progress bars stay disabled. The store logs its own per-file progress.

## Pull retries

- Each file allows 3 attempts. Backoff equals the attempt number in seconds: 1 second, then 2 seconds. No retry follows the last attempt.
- `OfflineModeIsEnabled` and `EntryNotFoundError` are permanent. The pull fails on the first attempt.
- An HTTP error status of 401, 403, or 404 is permanent. Every other HTTP status with a response is transient.
- An error whose type name contains a transient word retries. Transient words live in `app/models/pulling/adapters/constants.py`.
- An `OSError` retries unless the errno is a permanent filesystem fault: disk full, access denied, operation not permitted, read-only filesystem, or missing file.
- Any remaining error retries only when the error text contains a transient word.
- A failed pull raises `ArtifactPullError`. The message names the model, the file, the attempt count, and the cause.

## Load execution

- The loader walks artifact keys in sorted order. The first load failure aborts the boot.
- The session builds from `model.onnx` in the artifact directory. Each session gets fresh session options. `intra_op_threads` applies only when greater than zero.
- The tokenizer builds from the artifact directory with `local_files_only=True`. Load never contacts the hub.
- A session or tokenizer failure raises `ModelLoadError`. The message names the model, the path, and the cause.

## Sequence ceiling check

- The configured ceiling comes from `Settings`, per model. A missing ceiling entry raises `ModelLoadError`.
- The declared length comes from `max_length` in the artifact `tokenizer_config.json`. A missing, boolean, non-integer, or non-positive declared value counts as undeclared.
- A declared length below the configured ceiling fails the boot. A declared length at or above the ceiling passes. An undeclared length passes.
- An unreadable or non-object tokenizer config fails the boot with `ModelLoadError`.

## Provider check

- The requested provider list comes from `Settings.inference_providers`, in preference order.
- Every requested provider must appear in the session effective providers. The check compares by missing, never by equality: ONNX Runtime appends a fallback tail.
- A missing requested provider fails the boot with `ModelLoadError`. The message names the missing providers and the effective set.
- The loaded model reports the session effective provider list. The runtime reports the first entry as the active provider.
- Partial in-graph CPU placement is not this check's concern. Only the requested-provider effectiveness gate fails the boot.

## Warmup

- Warmup runs after load, before the port binds, per runtime in sorted key order.
- The warmup length is the preprocessor window. A length below 1 or past the model ceiling raises `EngineError` before any session call.
- Warmup executes a short pad-token probe, then one full production-shape call: window-length sequences at the model batch width.
- A corrupt artifact fails warmup. A failed warmup fails the boot.
- Boot logs warmup duration per model.

## Artifact identity in telemetry

- Each runtime carries the pinned revision and the effective providers from load.
- The analysis path stamps revision and active provider onto the live span per request. See [observability](observability.md).

[Back to the briefing](../SKILL.md)
