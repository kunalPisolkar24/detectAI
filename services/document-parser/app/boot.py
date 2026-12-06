"""Boot-time composition and shutdown for the FastAPI app."""

import logging
from collections.abc import AsyncGenerator
from contextlib import asynccontextmanager

from fastapi import FastAPI

from .config import ConfigFactory, Settings, deployment_flick
from .observability import Observability, build_observability_service
from .processing import (
    CleaningKnobs,
    DocumentProcessingService,
    build_default_extraction_service,
    build_default_service,
)

logger = logging.getLogger(__name__)


def resolve_settings(flick: str) -> Settings:
    return Settings.from_provider(ConfigFactory.create(flick))


def build_processing(settings: Settings, obs: Observability) -> DocumentProcessingService:
    validation = build_default_service(
        max_pdf_pages=settings.max_pdf_pages,
        docx_max_uncompressed_bytes=settings.docx_max_uncompressed_bytes,
    )
    extraction = build_default_extraction_service(
        processing_budget_seconds=settings.processing_budget_seconds,
        output_char_limit=settings.output_char_limit,
        cleaning_knobs=CleaningKnobs(
            header_repetition_ratio=settings.header_repetition_ratio,
            repetition_min_pages=settings.repetition_min_pages,
            header_edge_zone_ratio=settings.header_edge_zone_ratio,
            edge_zone_ratio=settings.edge_zone_ratio,
            edge_tolerance_ratio=settings.edge_tolerance_ratio,
            folio_monotonic_ratio=settings.folio_monotonic_ratio,
        ),
    )
    return DocumentProcessingService(validation, extraction, obs)


@asynccontextmanager
async def lifespan(app: FastAPI) -> AsyncGenerator[None]:
    flick = deployment_flick()
    settings = resolve_settings(flick)
    app.state.settings = settings
    obs = None
    try:
        obs = build_observability_service(settings, app, flick)
        app.state.observability = obs
        app.state.document_processing_service = build_processing(settings, obs)
        logger.info("config plane: %s", flick)
        logger.info("observability: %s", type(obs).__name__)
        yield
    finally:
        if obs is not None:
            logger.info("document parser shutdown complete")
            obs.shutdown()
