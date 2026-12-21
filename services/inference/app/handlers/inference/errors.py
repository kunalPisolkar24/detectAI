"""The contract's error semantics: bad input, shed load, or an internal fault."""

from typing import Any, NoReturn

import grpc
import structlog
from grpc import aio

from ...inference.errors import OverloadedError, UnknownModelError
from ...inference.preprocessing import InvalidDocument
from ...observability.interfaces import Observability
from .constants import INTERNAL_DETAIL, MAX_DETAIL_CHARS

logger = structlog.get_logger(__name__)


def status_for(error: Exception) -> tuple[grpc.StatusCode, str]:
    if isinstance(error, InvalidDocument):
        return grpc.StatusCode.INVALID_ARGUMENT, str(error)[:MAX_DETAIL_CHARS]
    if isinstance(error, UnknownModelError):
        return grpc.StatusCode.FAILED_PRECONDITION, str(error)[:MAX_DETAIL_CHARS]
    if isinstance(error, OverloadedError):
        return grpc.StatusCode.RESOURCE_EXHAUSTED, str(error)[:MAX_DETAIL_CHARS]
    return grpc.StatusCode.INTERNAL, INTERNAL_DETAIL


async def abort(
    context: aio.ServicerContext[Any, Any],
    observability: Observability,
    error: Exception,
) -> NoReturn:
    code, detail = status_for(error)
    if code is grpc.StatusCode.INTERNAL:
        logger.error("inference failed", error=str(error), exc_info=error)
    # The call failed: the board's error share counts it.
    observability.mark_failed(code.name)
    await context.abort(code, detail)
