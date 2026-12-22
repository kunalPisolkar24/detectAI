"""The serving lifecycle: stop signals, graceful drain, and final shutdown."""

import asyncio
import signal

import structlog
from grpc_health.v1 import health_pb2

from .constants import SERVICE_NAME
from .inputs import ServeInput

logger = structlog.get_logger(__name__)


async def serve(serve_input: ServeInput) -> None:
    """Serve until stopped, then drain the documents in flight."""
    server = serve_input.server
    health_servicer = serve_input.health_servicer
    await health_servicer.set("", health_pb2.HealthCheckResponse.SERVING)
    await health_servicer.set(SERVICE_NAME, health_pb2.HealthCheckResponse.SERVING)
    await server.start()
    logger.info("grpc server listening")

    await serve_input.stop.wait()
    serve_input.analysis.begin_draining()
    await health_servicer.enter_graceful_shutdown()
    await server.stop(grace=serve_input.grace)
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
