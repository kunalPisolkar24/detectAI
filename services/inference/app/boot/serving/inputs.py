"""Grouped inputs for the serving lifecycle."""

import asyncio
from dataclasses import dataclass

import grpc_health.v1._async as health_aio
from grpc import aio

from ...inference.interfaces import DocumentAnalyzer
from .constants import SHUTDOWN_GRACE_SECONDS


@dataclass(frozen=True, slots=True)
class ServeInput:
    server: aio.Server
    health_servicer: health_aio.HealthServicer
    stop: asyncio.Event
    analysis: DocumentAnalyzer
    grace: float = SHUTDOWN_GRACE_SECONDS
