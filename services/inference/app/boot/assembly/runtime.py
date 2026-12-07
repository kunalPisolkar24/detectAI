"""The assembled service, owned by the process until shutdown."""

import logging
from collections.abc import Mapping
from dataclasses import dataclass

from ...config import Settings
from ...inference.analysis import DocumentAnalysis
from ...inference.runtime import ModelRuntime
from ...observability import ObservabilityWiring

logger = logging.getLogger(__name__)


def close(runtimes: Mapping[str, ModelRuntime], wiring: ObservabilityWiring) -> None:
    """Close the pools first, then drain telemetry."""
    for key in sorted(runtimes):
        runtimes[key].close()
    # The last log is queued before the drain so it rides the flush out.
    logger.info("inference shutdown complete")
    wiring.observability.shutdown()


@dataclass
class Runtime:
    settings: Settings
    plane: str
    analysis: DocumentAnalysis
    wiring: ObservabilityWiring
    runtimes: Mapping[str, ModelRuntime]

    def close(self) -> None:
        close(self.runtimes, self.wiring)
