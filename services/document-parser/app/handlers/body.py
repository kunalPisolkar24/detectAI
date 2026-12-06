"""Bounded request reads and single-field multipart parsing."""

from collections.abc import AsyncGenerator

from fastapi import Request
from starlette.datastructures import FormData, UploadFile
from starlette.formparsers import MultiPartException, MultiPartParser

_FILE_FIELD = "file"


class MalformedUpload(Exception):
    """The body never yielded one usable file field."""


async def read_bounded(request: Request, cap: int) -> bytes:
    """Reads cap+1 bytes: one past the bound proves the breach, the rest is abandoned."""
    buffer = bytearray()
    async for chunk in request.stream():
        buffer += chunk
        if len(buffer) > cap:
            break
    return bytes(buffer)


async def file_part_bytes(request: Request, body: bytes, bound: int) -> tuple[bytes, str]:
    """Single `file` field, parsed once from the capped body; malformed and missing share one failure."""
    if request.headers.get("content-type") is None:
        # Starlette raises a bare KeyError on a missing Content-Type, not MultiPartException.
        raise MalformedUpload

    async def stream() -> AsyncGenerator[bytes, None]:
        yield body

    try:
        parser = MultiPartParser(headers=request.headers, stream=stream(), max_part_size=bound + 1)
        form = await parser.parse()
    except MultiPartException as error:
        raise MalformedUpload from error

    upload = form.get(_FILE_FIELD)
    if not isinstance(upload, UploadFile):
        raise MalformedUpload
    raw = await upload.read()
    await close_parts(form)
    return raw, upload.filename or ""


async def close_parts(form: FormData) -> None:
    for _name, value in form.multi_items():
        if isinstance(value, UploadFile):
            await value.close()
