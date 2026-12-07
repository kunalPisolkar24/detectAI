"""The process boot: assemble, serve, then drain."""

from .grpc import build_server
from .serving import serve, wait_for_signal
from .wiring import build


async def run() -> None:
    runtime = build()
    try:
        bundle = build_server(runtime)
        await serve(bundle.server, bundle.health, wait_for_signal(), runtime.analysis)
    finally:
        runtime.close()
