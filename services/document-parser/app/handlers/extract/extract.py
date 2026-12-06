"""The extract controller: bound, delegate, shape."""

from fastapi import Request

from .body import file_part_bytes, read_bounded, too_large_body
from .verdicts import process


async def extract(request: Request) -> dict[str, object]:
    bound = request.app.state.settings.upload_limit_bytes
    body = await read_bounded(request, bound)
    if len(body) > bound:
        raise too_large_body(bound)

    document, filename = await file_part_bytes(request, body, bound)
    outcome = process(request.app.state.document_processing_service, document)
    return {
        "filename": filename or "unknown",
        "content_type": outcome.mime,
        "text_length": len(outcome.text),
        "text": outcome.text,
        "truncated": outcome.truncated,
    }
