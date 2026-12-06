"""x-api-key guard at the HTTP edge: constant-time compare, generic refusal."""

import logging
import secrets
from collections.abc import Awaitable, Callable

from fastapi import Request, Response
from fastapi.responses import JSONResponse
from starlette.middleware.base import BaseHTTPMiddleware

logger = logging.getLogger(__name__)

_REJECT_DETAIL = "invalid or missing API key"
_PROTECTED_PATHS = frozenset({"/api/v1/extract"})


def credential_matches(expected: str, candidate: str | None) -> bool:
    """Constant-time compare on utf-8 bytes — a non-ASCII candidate is a mismatch, not a 500."""
    if candidate is None:
        return False
    try:
        candidate_bytes = candidate.encode("utf-8")
    except UnicodeEncodeError:
        return False
    return secrets.compare_digest(expected.encode("utf-8"), candidate_bytes)


class APIKeyMiddleware(BaseHTTPMiddleware):
    async def dispatch(
        self, request: Request, call_next: Callable[[Request], Awaitable[Response]]
    ) -> Response:
        if request.url.path in _PROTECTED_PATHS:
            candidate = request.headers.get("x-api-key")
            if not credential_matches(request.app.state.settings.api_key, candidate):
                logger.warning(
                    "authentication rejected on %s: %s key",
                    request.url.path,
                    "missing" if candidate is None else "invalid",
                )
                return JSONResponse(status_code=401, content={"detail": _REJECT_DETAIL})
        return await call_next(request)
