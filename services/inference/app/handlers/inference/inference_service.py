"""The RPC handlers over the analysis use case: primitives in, domain out."""

from __future__ import annotations

import asyncio
from collections.abc import AsyncIterator

from ...inference.inputs import AnalyzeDocumentInput
from ...inference.postprocessing import DocumentVerdict
from ...inference.types import AnalysisEvent
from .inputs import InferenceServiceDependencies


async def detect(
    deps: InferenceServiceDependencies,
    analyze_input: AnalyzeDocumentInput,
) -> DocumentVerdict:
    try:
        return await deps.analysis.analyze(analyze_input)
    except asyncio.CancelledError:
        deps.observability.mark_failed("CANCELLED")
        raise


async def analyze_document(
    deps: InferenceServiceDependencies,
    analyze_input: AnalyzeDocumentInput,
) -> AsyncIterator[AnalysisEvent]:
    try:
        async for event in deps.analysis.stream(analyze_input):
            yield event
    except asyncio.CancelledError:
        # A disconnect is not an Exception; the span would otherwise end OK.
        deps.observability.mark_failed("CANCELLED")
        raise
