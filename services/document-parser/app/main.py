import logging

from fastapi import FastAPI

from .api import api_router
from .boot import lifespan
from .middlewares import APIKeyMiddleware, RequestTelemetryMiddleware

# Stdout is the baseline destination; a wired build adds its OTel ride-along.
logging.basicConfig(level=logging.INFO)


app = FastAPI(title="Document Parser", lifespan=lifespan)
app.add_middleware(RequestTelemetryMiddleware)
app.add_middleware(APIKeyMiddleware)
app.include_router(api_router)
