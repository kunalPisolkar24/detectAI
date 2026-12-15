"""gRPC server assembly: registrations, interceptor order, and the port bind."""

import grpc_health.v1._async as health_aio
from grpc import aio
from grpc_health.v1 import health_pb2_grpc
from grpc_reflection.v1alpha import reflection

from proto.inference import inference_service_pb2_grpc as pb_grpc

from ...config.types import DeploymentEnvironment
from ...handlers.inference.inputs import InferenceServiceDependencies
from ...handlers.inference.servicer import InferenceServiceServicer
from ...handlers.interceptors.auth import ApiKeyAuthInterceptor
from ...handlers.interceptors.constants import HEALTH_METHODS
from ...handlers.interceptors.inputs import ApiKeyAuthInterceptorDependencies
from ..assembly.types import Runtime
from .constants import REFLECTION_METHOD, SERVICE_NAME
from .types import ServerBundle


def build_server(runtime: Runtime) -> ServerBundle:
    """Register the contract on a server and bind it before serving starts."""
    settings = runtime.settings
    seam = runtime.wiring.observability
    open_methods = HEALTH_METHODS
    if runtime.plane is DeploymentEnvironment.DEV:
        open_methods = open_methods | {REFLECTION_METHOD}

    interceptors: list[aio.ServerInterceptor] = []
    if runtime.wiring.server_interceptor is not None:
        # The trace must wrap the auth gate, or a rejected call leaves no trace.
        interceptors.append(runtime.wiring.server_interceptor)
    interceptors.append(
        ApiKeyAuthInterceptor(
            ApiKeyAuthInterceptorDependencies(
                api_key=settings.api_key, open_methods=open_methods, observability=seam
            )
        )
    )

    server = aio.server(
        interceptors=interceptors,
        maximum_concurrent_rpcs=settings.max_inflight_requests,
    )
    health_servicer = health_aio.HealthServicer()
    health_pb2_grpc.add_HealthServicer_to_server(health_servicer, server)
    pb_grpc.add_InferenceServiceServicer_to_server(
        InferenceServiceServicer(
            InferenceServiceDependencies(analysis=runtime.analysis, observability=seam)
        ),
        server,
    )
    if runtime.plane is DeploymentEnvironment.DEV:
        reflection.enable_server_reflection([SERVICE_NAME], server)

    bound = server.add_insecure_port(f"[::]:{settings.grpc_port}")
    if bound == 0:
        raise RuntimeError(f"failed to bind port {settings.grpc_port}")
    return ServerBundle(server, health_servicer, bound)
