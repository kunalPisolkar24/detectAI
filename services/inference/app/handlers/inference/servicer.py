"""The generated contract's adapter: wire shapes in, handler calls, wire out."""

from __future__ import annotations

import asyncio

from grpc import aio

from proto.inference import detection_pb2
from proto.inference import inference_service_pb2 as pb
from proto.inference import inference_service_pb2_grpc as pb_grpc

from ...inference.analysis import (
    AnalysisFinished,
    AnalysisProgress,
    AnalysisStarted,
    DocumentAnalysis,
)
from ...inference.errors import InferenceError
from ...observability.contract import Observability
from . import inference_service
from .errors import abort
from .mapper import (
    normalize_model_id,
    should_send_progress,
    to_detection_result,
    to_progress_event,
    to_result_event,
    to_started_event,
)


class InferenceServiceServicer(pb_grpc.InferenceServiceServicer):
    def __init__(self, analysis: DocumentAnalysis, observability: Observability) -> None:
        self._analysis = analysis
        self._observability = observability

    async def Detect(
        self,
        request: pb.DetectRequest,
        context: aio.ServicerContext[pb.DetectRequest, detection_pb2.DetectionResult],
    ) -> detection_pb2.DetectionResult:
        model_id = normalize_model_id(request.model_id)
        try:
            verdict = await inference_service.detect(
                self._analysis, self._observability, request.text, model_id
            )
        except asyncio.CancelledError:
            raise
        except Exception as error:  # noqa: BLE001 - every failure has a contract status
            await abort(context, self._observability, error)
        return to_detection_result(model_id, verdict)

    async def AnalyzeDocument(
        self,
        request: pb.AnalyzeDocumentRequest,
        context: aio.ServicerContext[pb.AnalyzeDocumentRequest, pb.AnalyzeDocumentEvent],
    ):
        model_id = normalize_model_id(request.model_id)
        last_sent = 0
        try:
            events = inference_service.analyze_document(
                self._analysis, self._observability, request.text, model_id
            )
            async for event in events:
                if isinstance(event, AnalysisStarted):
                    yield to_started_event(event)
                elif isinstance(event, AnalysisProgress):
                    if should_send_progress(event, last_sent):
                        last_sent = event.processed_chunks
                        yield to_progress_event(event)
                elif isinstance(event, AnalysisFinished):
                    yield to_result_event(model_id, event)
                else:
                    raise InferenceError(f"unknown analysis event: {type(event).__name__}")
        except asyncio.CancelledError:
            raise
        except Exception as error:  # noqa: BLE001 - every failure has a contract status
            await abort(context, self._observability, error)
