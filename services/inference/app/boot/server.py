"""The serving lifecycle: stop signals, graceful drain, and final shutdown."""

import asyncio
import logging
import signal

import grpc_health.v1._async as health_aio
from grpc import aio
from grpc_health.v1 import health_pb2

from ..api.router import SERVICE_NAME
from ..inference.analysis import DocumentAnalysis

# How long the server waits for the documents in flight when it stops.
_SHUTDOWN_GRACE_SECONDS = 120

logger = logging.getLogger(__name__)


async def serve(
    server: aio.Server,
    health_servicer: health_aio.HealthServicer,
    stop: asyncio.Event,
    analysis: DocumentAnalysis,
    grace: float = _SHUTDOWN_GRACE_SECONDS,
) -> None:
    """Serve until stopped, then drain the documents in flight."""
    await health_servicer.set("", health_pb2.HealthCheckResponse.SERVING)
    await health_servicer.set(SERVICE_NAME, health_pb2.HealthCheckResponse.SERVING)
    await server.start()
    logger.info("grpc server listening")

    await stop.wait()
    analysis.begin_draining()
    await health_servicer.enter_graceful_shutdown()
    await server.stop(grace=grace)
    logger.info("grpc server stopped")


def wait_for_signal() -> asyncio.Event:
    """The event SIGTERM or SIGINT sets, with a fallback for loops without handlers."""
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGTERM, signal.SIGINT):
        try:
            loop.add_signal_handler(sig, stop.set)
        except NotImplementedError:
            signal.signal(sig, lambda *_: stop.set())
    return stop
