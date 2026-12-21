"""The assembled service, owned by the process until shutdown."""

from collections.abc import Mapping
from dataclasses import dataclass

import structlog

from ...config.settings import Settings
from ...config.types import DeploymentEnvironment
from ...inference.interfaces import DocumentAnalyzer
from ...inference.types import ModelRuntime
from ...observability.types import ObservabilityWiring

logger = structlog.get_logger(__name__)


def close(runtimes: Mapping[str, ModelRuntime], wiring: ObservabilityWiring) -> None:
    """Close the pools first, then drain telemetry."""
    for key in sorted(runtimes):
        runtimes[key].close()
    # The last log is queued before the drain so it rides the flush out.
    logger.info("inference shutdown complete")
    wiring.observability.shutdown()


@dataclass(slots=True)
class Runtime:
    settings: Settings
    plane: DeploymentEnvironment
    analysis: DocumentAnalyzer
    wiring: ObservabilityWiring
    runtimes: Mapping[str, ModelRuntime]

    def close(self) -> None:
        close(self.runtimes, self.wiring)
