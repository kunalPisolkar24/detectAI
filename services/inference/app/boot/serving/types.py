"""The built gRPC server bundle handed to the serving lifecycle."""

from dataclasses import dataclass

import grpc_health.v1._async as health_aio
from grpc import aio


@dataclass(frozen=True, slots=True)
class ServerBundle:
    server: aio.Server
    health: health_aio.HealthServicer
    port: int
