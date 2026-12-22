"""The per-model file sets and the pull abort poll, single-sourced."""

# The file names inference needs per model; the dir comes from Settings so a
# different build directory keeps working without touching these lists.
FLARE_FILE_NAMES = (
    "model.onnx",
    "model.onnx.data",
    "tokenizer.json",
    "tokenizer_config.json",
    "special_tokens_map.json",
)
SPARK_FILE_NAMES = (
    "config.json",
    "model.onnx",
    "model.onnx.data",
    "tokenizer.json",
    "tokenizer_config.json",
    "special_tokens_map.json",
)

# The file set per model: the two pinned artifacts ship different files.
MODEL_FILE_NAMES = {"flare": FLARE_FILE_NAMES, "spark": SPARK_FILE_NAMES}

# How often the abort checks for a sibling's failure while a pull is in flight.
POLL_SECONDS = 0.1
