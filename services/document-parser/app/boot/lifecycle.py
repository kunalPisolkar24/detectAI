"""The lifespan: resolve once, wire state, flush observability on the way out."""

import logging
from collections.abc import AsyncGenerator
from contextlib import asynccontextmanager

from fastapi import FastAPI

from ..config import deployment_flick
from ..observability import BuildObservabilityInput, build_observability_service
from .wiring import build_processing, resolve_settings

logger = logging.getLogger(__name__)


@asynccontextmanager
async def lifespan(app: FastAPI) -> AsyncGenerator[None]:
    flick = deployment_flick()
    settings = resolve_settings(flick)
    app.state.settings = settings
    obs = None
    try:
        obs = build_observability_service(
            BuildObservabilityInput(settings=settings, app=app, flick=flick)
        )
        app.state.observability = obs
        app.state.document_processing_service = build_processing(settings, obs)
        logger.info("config plane: %s", flick)
        logger.info("observability: %s", type(obs).__name__)
        yield
    finally:
        if obs is not None:
            logger.info("document parser shutdown complete")
            obs.shutdown()
