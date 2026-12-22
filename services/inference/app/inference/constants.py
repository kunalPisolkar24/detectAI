"""Shared inference constants, single-sourced."""

# The engine pool's width: how many forward passes one model may run at once.
# The serving slice's knob (MAX_CONCURRENT_BATCHES) sets it, and the admission
# permit is the same width, so the pool never queues behind itself.
ENGINE_POOL_WORKERS = 2
