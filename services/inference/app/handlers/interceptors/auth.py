"""The x-api-key gate: probes and the dev schema are the only open methods."""

from __future__ import annotations

import hmac
from typing import Any

import grpc
from grpc import aio

from ...observability import NullObservability
from ...observability.contract import Observability

HEALTH_METHODS = frozenset({
    "/grpc.health.v1.Health/Check",
    "/grpc.health.v1.Health/Watch",
})

_KEY = "x-api-key"
_DENY_DETAIL = "Missing or invalid API key"


class ApiKeyAuthInterceptor(aio.ServerInterceptor):
    def __init__(
        self,
        api_key: str,
        open_methods: frozenset[str] = HEALTH_METHODS,
        observability: Observability | None = None,
    ) -> None:
        self._api_key = api_key
        self._open_methods = open_methods
        self._observability = observability or NullObservability()

    async def intercept_service(self, continuation, handler_call_details):
        if handler_call_details.method in self._open_methods:
            return await continuation(handler_call_details)

        provided = _metadata_value(handler_call_details.invocation_metadata, _KEY)
        if isinstance(provided, str) and hmac.compare_digest(provided, self._api_key):
            return await continuation(handler_call_details)

        return _deny(await continuation(handler_call_details), self._observability)


def _metadata_value(invocation_metadata, name: str) -> str | bytes | None:
    for key, value in invocation_metadata or ():
        if key.lower() == name:
            return value
    return None


def _deny(handler: Any, observability: Observability) -> Any:
    async def unary(request: Any, context: Any) -> None:
        observability.mark_failed(grpc.StatusCode.UNAUTHENTICATED.name)
        await context.abort(grpc.StatusCode.UNAUTHENTICATED, _DENY_DETAIL)

    async def stream(request: Any, context: Any):
        observability.mark_failed(grpc.StatusCode.UNAUTHENTICATED.name)
        await context.abort(grpc.StatusCode.UNAUTHENTICATED, _DENY_DETAIL)
        yield  # unreachable: abort raises; the yield makes this a streaming handler

    if handler is None:
        return grpc.unary_unary_rpc_method_handler(unary)

    constructors: dict[tuple[bool, bool], Any] = {
        (False, False): grpc.unary_unary_rpc_method_handler,
        (False, True): grpc.unary_stream_rpc_method_handler,
        (True, False): grpc.stream_unary_rpc_method_handler,
        (True, True): grpc.stream_stream_rpc_method_handler,
    }
    response_streaming = bool(handler.response_streaming)
    behavior = stream if response_streaming else unary
    return constructors[(bool(handler.request_streaming), response_streaming)](
        behavior,
        request_deserializer=handler.request_deserializer,
        response_serializer=handler.response_serializer,
    )
