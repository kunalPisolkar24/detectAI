"""The fail-closed boot: assemble every stage, then serve and drain."""

import logging
from collections.abc import Mapping

from ..api.router import build_server
from ..inference.analysis import DocumentAnalysis
from ..inference.runtime import ModelRuntime
from ..observability import build_observability_service
from .server import serve, wait_for_signal
from .wiring import (
    build_runtimes,
    close_runtimes,
    ensure_model_artifacts,
    load_models,
    resolve_plane,
    resolve_settings,
    warm_runtimes,
)

logger = logging.getLogger(__name__)


async def run() -> None:
    """Resolve the plane, build the service, then serve until a stop signal."""
    plane = resolve_plane()
    settings = resolve_settings(plane)

    # The gate flips on the endpoint: unset installs nothing, set wires the
    # OTel ride-along and the interceptor the gRPC server carries.
    wiring = build_observability_service(settings, plane)
    logger.info("observability: %s", type(wiring.observability).__name__)

    runtimes: Mapping[str, ModelRuntime] = {}
    try:
        artifacts = ensure_model_artifacts(settings)
        loaded = load_models(settings, artifacts)
        runtimes = build_runtimes(settings, loaded)
        warm_runtimes(runtimes)

        analysis = DocumentAnalysis(
            runtimes,
            threshold=settings.ai_detection_threshold,
            observability=wiring.observability,
        )
        bundle = build_server(
            port=settings.grpc_port,
            api_key=settings.api_key,
            analysis=analysis,
            max_inflight_requests=settings.max_inflight_requests,
            enable_reflection=plane == "dev",
            server_interceptor=wiring.server_interceptor,
            observability=wiring.observability,
        )
        await serve(bundle.server, bundle.health, wait_for_signal(), analysis)
    finally:
        close_runtimes(runtimes)
        # The final log is queued before the drain so it rides the flush out.
        logger.info("inference shutdown complete")
        wiring.observability.shutdown()
