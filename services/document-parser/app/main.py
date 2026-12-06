import logging

from fastapi import FastAPI

from .api import api_router
from .boot import lifespan

# Stdout is the baseline destination; a wired build adds its OTel ride-along.
logging.basicConfig(level=logging.INFO)


app = FastAPI(title="Document Parser", lifespan=lifespan)
app.include_router(api_router)
