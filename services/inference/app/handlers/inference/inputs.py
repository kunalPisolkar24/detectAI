"""Grouped construction inputs for the RPC handler functions and the servicer."""

from dataclasses import dataclass

from ...inference.interfaces import DocumentAnalyzer
from ...observability.interfaces import Observability


@dataclass(frozen=True, slots=True)
class InferenceServiceDependencies:
    analysis: DocumentAnalyzer
    observability: Observability
