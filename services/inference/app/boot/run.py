"""The process boot: assemble, serve, then drain."""

from .assembly.wiring import build
from .serving.grpc import build_server
from .serving.inputs import ServeInput
from .serving.lifecycle import serve, wait_for_signal


async def run() -> None:
    runtime = build()
    try:
        bundle = build_server(runtime)
        await serve(
            ServeInput(
                server=bundle.server,
                health_servicer=bundle.health,
                stop=wait_for_signal(),
                analysis=runtime.analysis,
            )
        )
    finally:
        runtime.close()
