"""The artifact logit shape and the warmup probe, single-sourced."""

# The shape the artifacts' logits come back in, and the column that holds the AI class.
LOGIT_COLUMNS = 2
AI_COLUMN = 1

# The probe length: a valid vocabulary entry per position, so the graph runs
# end to end in milliseconds and a corrupt artifact fails the boot fast.
PROBE_TOKENS = 8
