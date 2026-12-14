"""The RPC handlers over the analysis use case: primitives in, domain out."""

from __future__ import annotations

import asyncio
from collections.abc import AsyncIterator

from ...inference.analysis import (
    AnalysisFinished,
    AnalysisProgress,
    AnalysisStarted,
    DocumentAnalysis,
)
from ...inference.postprocessing import DocumentVerdict
from ...observability.contract import Observability

AnalysisEvent = AnalysisStarted | AnalysisProgress | AnalysisFinished


async def detect(
    analysis: DocumentAnalysis,
    observability: Observability,
    text: str,
    model_id: str,
) -> DocumentVerdict:
    try:
        return await analysis.analyze(text, model_id)
    except asyncio.CancelledError:
        observability.mark_failed("CANCELLED")
        raise


async def analyze_document(
    analysis: DocumentAnalysis,
    observability: Observability,
    text: str,
    model_id: str,
) -> AsyncIterator[AnalysisEvent]:
    try:
        async for event in analysis.stream(text, model_id):
            yield event
    except asyncio.CancelledError:
        # A disconnect is not an Exception; the span would otherwise end OK.
        observability.mark_failed("CANCELLED")
        raise
