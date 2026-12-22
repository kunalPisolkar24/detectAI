"""Boot-time composition: resolve the plane and assemble a Runtime."""

import time
from collections.abc import Mapping
from pathlib import Path

import structlog

from ...config import ConfigFactory, Settings, deployment_flick
from ...config.types import DeploymentEnvironment
from ...inference.engine import OnnxEngine
from ...inference.engine.inputs import OnnxEngineDependencies
from ...inference.inputs import AnalysisDependencies, BuildRuntimeInput
from ...inference.preprocessing import DocumentPreprocessor, FastTokenizer
from ...inference.preprocessing.inputs import PreprocessingDependencies
from ...inference.runtime import build_runtime
from ...inference.service import DocumentAnalysis
from ...inference.types import ModelRuntime
from ...models import LoadedModel, ModelArtifactManager, ModelSpecs
from ...models.loading import OnnxModelLoader
from ...models.loading.inputs import OnnxModelLoaderDependencies
from ...models.pulling import HuggingFaceStore
from ...models.pulling.inputs import ModelArtifactManagerDependencies
from ...observability import build_observability_service
from ...observability.inputs import BuildObservabilityInput
from ...observability.logger import configure_logging
from .types import Runtime, close

logger = structlog.get_logger(__name__)


def build() -> Runtime:
    """Resolve, pull, load, warm, and assemble; a failure closes what was built."""
    plane = resolve_plane()
    settings = resolve_settings(plane)

    wiring = build_observability_service(
        BuildObservabilityInput(settings=settings, flick=plane)
    )
    logger.info("observability", realization=type(wiring.observability).__name__)

    runtimes: Mapping[str, ModelRuntime] = {}
    try:
        artifacts = ensure_model_artifacts(settings)
        loaded = load_models(settings, artifacts)
        runtimes = build_runtimes(settings, loaded)
        warm_runtimes(runtimes)
        analysis = DocumentAnalysis(
            AnalysisDependencies(
                runtimes=runtimes,
                threshold=settings.ai_detection_threshold,
                observability=wiring.observability,
            )
        )
        return Runtime(settings, plane, analysis, wiring, runtimes)
    except Exception:
        close(runtimes, wiring)
        raise


def resolve_plane() -> DeploymentEnvironment:
    return deployment_flick()


def resolve_settings(flick: DeploymentEnvironment) -> Settings:
    provider = ConfigFactory.create(flick)
    settings = Settings.from_provider(provider)
    configure_logging(
        settings.log_level,
        service=settings.otel_service_name,
        version=settings.otel_service_version or "dev",
        environment=str(flick),
    )
    logger.info("config plane", plane=str(flick))
    return settings


def ensure_model_artifacts(settings: Settings) -> Mapping[str, Path]:
    store = HuggingFaceStore(
        root=Path(settings.model_cache_dir), token=settings.hf_token
    )
    deps = ModelArtifactManagerDependencies(
        specs=ModelSpecs.from_settings(settings), store=store
    )
    return ModelArtifactManager(deps).ensure_all()


def load_models(
    settings: Settings, artifacts: Mapping[str, Path]
) -> Mapping[str, LoadedModel]:
    loader = OnnxModelLoader(
        OnnxModelLoaderDependencies(
            providers=settings.inference_providers,
            ceilings=settings.max_sequence_lengths(),
            intra_op_threads=settings.ort_intra_op_threads,
        )
    )
    return loader.load_all(artifacts)


def build_runtimes(
    settings: Settings, loaded: Mapping[str, LoadedModel]
) -> Mapping[str, ModelRuntime]:
    runtimes: dict[str, ModelRuntime] = {}
    for key, model in sorted(loaded.items()):
        tokenizer = FastTokenizer(model.tokenizer)
        batch_size = settings.batch_size_for(key)
        preprocessor = DocumentPreprocessor(
            PreprocessingDependencies(
                tokenizer=tokenizer,
                chunk_token_limit=settings.chunk_token_limit,
                model_max_sequence_length=model.max_sequence_length,
                max_text_chars=settings.max_text_chars,
                chunk_token_overlap=settings.chunk_token_overlap,
            )
        )
        engine = OnnxEngine(
            OnnxEngineDependencies(
                session=model.session,
                pad_token_id=tokenizer.pad_token_id,
                max_sequence_length=model.max_sequence_length,
                batch_size=batch_size,
            )
        )
        runtimes[key] = build_runtime(
            BuildRuntimeInput(
                key=key,
                preprocessor=preprocessor,
                engine=engine,
                batch_size=batch_size,
                max_inflight=settings.max_concurrent_batches,
                revision=settings.model_settings(key).revision,
                providers=model.providers,
            )
        )
    logger.info(
        "model runtimes ready",
        runtimes=", ".join(
            f"{key} (batch {runtime.batch_size})"
            for key, runtime in sorted(runtimes.items())
        ),
    )
    return runtimes


def warm_runtimes(runtimes: Mapping[str, ModelRuntime]) -> None:
    for key, runtime in sorted(runtimes.items()):
        started = time.perf_counter()
        runtime.engine.warmup(runtime.preprocessor.window_tokens)
        logger.info("model warmed up", model=key, seconds=time.perf_counter() - started)
