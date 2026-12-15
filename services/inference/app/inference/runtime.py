"""The per-model runtime factory: one model's bundle and its two executor pools."""

from concurrent.futures import ThreadPoolExecutor

from .inputs import BuildRuntimeInput
from .types import ModelRuntime


def build_runtime(build: BuildRuntimeInput) -> ModelRuntime:
    """One model's bundle: the preprocessor, the engine, and the two executor pools."""
    return ModelRuntime(
        key=build.key,
        preprocessor=build.preprocessor,
        engine=build.engine,
        batch_size=build.batch_size,
        preparation_executor=ThreadPoolExecutor(
            thread_name_prefix=f"{build.key}-preparation"
        ),
        engine_executor=ThreadPoolExecutor(
            max_workers=build.max_inflight, thread_name_prefix=f"{build.key}-engine"
        ),
        max_inflight=build.max_inflight,
        revision=build.revision,
        providers=build.providers,
    )
