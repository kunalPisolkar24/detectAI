"""Wire-boundary constants shared by the mapper and the error mapping."""

# The model the contract serves when a request names none.
DEFAULT_MODEL_ID = "spark"

# The progress events a document may carry: one per this many completed chunks.
MAX_PROGRESS_EVENTS = 20

INTERNAL_DETAIL = "Internal Inference Error"
MAX_DETAIL_CHARS = 500
