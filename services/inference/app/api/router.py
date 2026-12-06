"""The gRPC surface: interceptor order, registrations, and the port bind."""

from dataclasses import dataclass

import grpc_health.v1._async as health_aio
from grpc import aio
from grpc_health.v1 import health_pb2_grpc
from grpc_reflection.v1alpha import reflection

from proto import ai_service_pb2 as pb
from proto import ai_service_pb2_grpc as pb_grpc

from ..handlers.ai_service import AIServiceServicer
from ..handlers.interceptors.auth import HEALTH_METHODS, ApiKeyAuthInterceptor
from ..inference.analysis import DocumentAnalysis
from ..observability import NullObservability
from ..observability.contract import Observability

# The service's own name in the health and reflection registries, taken from the contract.
SERVICE_NAME = pb.DESCRIPTOR.services_by_name["AIService"].full_name

# The reflection method: the schema only, no inference capacity behind it.
REFLECTION_METHOD = f"/{reflection.SERVICE_NAME}/ServerReflectionInfo"


@dataclass(frozen=True)
class ServerBundle:
    """The assembled server, its health servicer, and the port it bound."""

    server: aio.Server
    health: health_aio.HealthServicer
    port: int


def build_server(
    port: int,
    api_key: str,
    analysis: DocumentAnalysis,
    max_inflight_requests: int,
    enable_reflection: bool = False,
    server_interceptor: aio.ServerInterceptor | None = None,
    observability: Observability | None = None,
) -> ServerBundle:
    """Register the contract on a server and bind it before serving starts."""
    open_methods = HEALTH_METHODS
    if enable_reflection:
        open_methods = open_methods | {REFLECTION_METHOD}
    seam = observability or NullObservability()
    interceptors: list[aio.ServerInterceptor] = []
    if server_interceptor is not None:
        # Outermost: the trace must wrap the auth gate, or a rejected call leaves no trace.
        interceptors.append(server_interceptor)
    interceptors.append(ApiKeyAuthInterceptor(api_key, open_methods, seam))
    server = aio.server(
        interceptors=interceptors,
        maximum_concurrent_rpcs=max_inflight_requests,
    )
    health_servicer = health_aio.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    pb_grpc.add_AIServiceServicer_to_server(
        AIServiceServicer(analysis, seam), server
    )
    if enable_reflection:
        reflection.enable_server_reflection([SERVICE_NAME], server)

    bound = server.add_insecure_port(f"[::]:{port}")
    if bound == 0:
        raise RuntimeError(f"failed to bind port {port}")
    return ServerBundle(server, health_servicer, bound)
