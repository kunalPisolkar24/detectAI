"""Credential floors, model pins, and boot defaults shared by the config planes."""

import re

API_KEY_MIN_LENGTH = 16

# Mirrors the Orbit declaration's floor: boot and seeding demand the same pair or none.
NEW_RELIC_LICENSE_KEY_MIN_LENGTH = 16

# The pull defaults: public repos, pinned to the reviewed artifact builds.
FLARE_MODEL_REPO = "kpisolkar24/detect-ai-flare"
FLARE_MODEL_REVISION = "27f289bbd45063a28be75450863c784574fad76f"
FLARE_MODEL_DIR = "onnx/fp32"
SPARK_MODEL_REPO = "kpisolkar24/detect-ai-spark"
SPARK_MODEL_REVISION = "b0ab87257cc240d66622c2482270ec726e16c553"
SPARK_MODEL_DIR = "onnx/fp16"

# The model keys the service serves. One list, owned here, so the pull specs
# and the per-model knobs cannot drift apart.
MODEL_KEYS = ("flare", "spark")

# The sequence ceiling per model: the length the artifact's build was trained
# and numerically validated at. Both pinned artifacts declare 512 - one in its
# tokenizer config, one only in its export metadata - so the ceiling is
# configured rather than guessed out of a file that may not say.
MODEL_MAX_SEQUENCE_LENGTH_DEFAULT = 512

# The submission bound default: the document-parser cap's scale (~1M chars).
MAX_TEXT_CHARS_DEFAULT = 1_000_000

# The chunk window default: the total sequence length per chunk, special
# tokens included; the model ceiling clamps it down.
CHUNK_TOKEN_LIMIT_DEFAULT = 512

# The chunk overlap default: tokens of preceding context carried in a
# chunk's model input; 0 is no overlap.
CHUNK_TOKEN_OVERLAP_DEFAULT = 0

# The per-model batch width defaults: the widest call each engine accepts.
# Flare's fp32 build is the expensive one to warm and score on CPU, so its
# default sits below spark's; both are CPU-safe until the GPU sweep measures
# the real ones.
FLARE_BATCH_SIZE_DEFAULT = 2
SPARK_BATCH_SIZE_DEFAULT = 4

# The engine pool's width per model: how many forward passes a model may run
# at once. It is the model's admission too - a permit wider than the pool
# would queue documents instead of shedding them.
MAX_CONCURRENT_BATCHES_DEFAULT = 2

# The requests the server services at once, across every model. It is the
# outer bound: the per-model permit sheds first, and this one keeps the
# server's own handlers from piling up behind it.
MAX_INFLIGHT_REQUESTS_DEFAULT = 8

# The verdict threshold default: the AI probability at which a document reads
# as AI. The house cutoff, not a measurement - the artifacts score everything
# above 0.9875, so nothing calibrates it yet.
AI_DETECTION_THRESHOLD_DEFAULT = 0.5

GIT_SHA_PATTERN = re.compile(r"^[0-9a-f]{40}$")

DEFAULT_LOG_LEVEL = "info"

# Pure strings so Settings never imports onnxruntime; the loader consumes the names.
EXECUTION_PROVIDERS = frozenset(
    {
        "CPUExecutionProvider",
        "CUDAExecutionProvider",
        "TensorrtExecutionProvider",
        "ROCMExecutionProvider",
    }
)
