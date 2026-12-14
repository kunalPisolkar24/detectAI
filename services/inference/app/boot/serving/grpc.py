"""gRPC server assembly: registrations, interceptor order, and the port bind."""

from dataclasses import dataclass

import grpc_health.v1._async as health_aio
from grpc import aio
from grpc_health.v1 import health_pb2_grpc
from grpc_reflection.v1alpha import reflection

from proto.inference import inference_service_pb2 as pb
from proto.inference import inference_service_pb2_grpc as pb_grpc

from ...handlers.inference.servicer import InferenceServiceServicer
from ...handlers.interceptors.auth import HEALTH_METHODS, ApiKeyAuthInterceptor
from ..assembly.runtime import Runtime

SERVICE_NAME = pb.DESCRIPTOR.services_by_name["InferenceService"].full_name
REFLECTION_METHOD = f"/{reflection.SERVICE_NAME}/ServerReflectionInfo"


@dataclass(frozen=True)
class ServerBundle:
    server: aio.Server
    health: health_aio.HealthServicer
    port: int


def build_server(runtime: Runtime) -> ServerBundle:
    """Register the contract on a server and bind it before serving starts."""
    settings = runtime.settings
    seam = runtime.wiring.observability
    open_methods = HEALTH_METHODS
    if runtime.plane == "dev":
        open_methods = open_methods | {REFLECTION_METHOD}

    interceptors: list[aio.ServerInterceptor] = []
    if runtime.wiring.server_interceptor is not None:
        # The trace must wrap the auth gate, or a rejected call leaves no trace.
        interceptors.append(runtime.wiring.server_interceptor)
    interceptors.append(ApiKeyAuthInterceptor(settings.api_key, open_methods, seam))

    server = aio.server(
        interceptors=interceptors,
        maximum_concurrent_rpcs=settings.max_inflight_requests,
    )
    health_servicer = health_aio.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    pb_grpc.add_InferenceServiceServicer_to_server(InferenceServiceServicer(runtime.analysis, seam), server)
    if runtime.plane == "dev":
        reflection.enable_server_reflection([SERVICE_NAME], server)

    bound = server.add_insecure_port(f"[::]:{settings.grpc_port}")
    if bound == 0:
        raise RuntimeError(f"failed to bind port {settings.grpc_port}")
    return ServerBundle(server, health_servicer, bound)
