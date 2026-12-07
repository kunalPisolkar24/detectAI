"""The contract's error semantics: bad input, shed load, or an internal fault."""

import logging
from typing import Any, NoReturn

import grpc
from grpc import aio

from ...inference.errors import OverloadedError, UnknownModelError
from ...inference.preprocessing import InvalidDocument
from ...observability.contract import Observability

logger = logging.getLogger(__name__)

_INTERNAL_DETAIL = "Internal Inference Error"
_MAX_DETAIL_CHARS = 500


def status_for(error: Exception) -> tuple[grpc.StatusCode, str]:
    if isinstance(error, (InvalidDocument, UnknownModelError)):
        return grpc.StatusCode.INVALID_ARGUMENT, str(error)[:_MAX_DETAIL_CHARS]
    if isinstance(error, OverloadedError):
        return grpc.StatusCode.RESOURCE_EXHAUSTED, str(error)[:_MAX_DETAIL_CHARS]
    return grpc.StatusCode.INTERNAL, _INTERNAL_DETAIL


async def abort(
    context: aio.ServicerContext[Any, Any], observability: Observability, error: Exception
) -> NoReturn:
    code, detail = status_for(error)
    if code is grpc.StatusCode.INTERNAL:
        logger.error("inference failed: %s", error, exc_info=error)
    # The call failed: the board's error share counts it.
    observability.mark_failed(code.name)
    await context.abort(code, detail)
