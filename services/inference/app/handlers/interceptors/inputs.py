"""Grouped construction inputs for the API-key interceptor."""

from dataclasses import dataclass

from ...observability.interfaces import Observability
from .constants import HEALTH_METHODS


@dataclass(frozen=True, slots=True)
class ApiKeyAuthInterceptorDependencies:
    api_key: str
    open_methods: frozenset[str] = HEALTH_METHODS
    observability: Observability | None = None
