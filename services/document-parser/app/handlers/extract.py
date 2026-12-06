"""The extract controller: bracket, bound, delegate, shape."""

from fastapi import Request

from .body import MalformedUpload, file_part_bytes, read_bounded
from .verdicts import malformed_upload, oversized_body, process


async def extract(request: Request) -> dict[str, object]:
    observability = request.app.state.observability
    with observability.track_request():
        bound = request.app.state.settings.upload_limit_bytes
        body = await read_bounded(request, bound)
        if len(body) > bound:
            observability.record_rejection("too_large")
            raise oversized_body(bound)

        try:
            document, filename = await file_part_bytes(request, body, bound)
        except MalformedUpload as error:
            observability.record_rejection("malformed")
            raise malformed_upload() from error

        outcome = process(request.app.state.document_processing_service, document)
        return {
            "filename": filename or "unknown",
            "content_type": outcome.mime,
            "text_length": len(outcome.text),
            "text": outcome.text,
            "truncated": outcome.truncated,
        }
