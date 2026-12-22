"""The observability factory's product: the seam plus the server interceptor."""

from __future__ import annotations

from dataclasses import dataclass
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from grpc import aio

    from .interfaces import Observability


@dataclass(frozen=True, slots=True)
class ObservabilityWiring:
    """What the boot needs: the seam to inject, and the interceptor for the server."""

    observability: Observability
    server_interceptor: aio.ServerInterceptor | None
