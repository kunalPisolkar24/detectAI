"""The process boot: assemble, serve, then drain."""

from .assembly.wiring import build
from .serving.grpc import build_server
from .serving.lifecycle import serve, wait_for_signal


async def run() -> None:
    runtime = build()
    try:
        bundle = build_server(runtime)
        await serve(bundle.server, bundle.health, wait_for_signal(), runtime.analysis)
    finally:
        runtime.close()
