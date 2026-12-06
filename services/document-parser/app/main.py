import logging

from fastapi import FastAPI

from .api.extract import router as extract_router
from .boot import lifespan

# Stdout is the baseline destination; a wired build adds its OTel ride-along.
logging.basicConfig(level=logging.INFO)


app = FastAPI(title="Document Parser", lifespan=lifespan)
app.include_router(extract_router)


@app.get("/api/v1/health")
def health() -> dict[str, str]:
    return {"status": "ok"}


@app.get("/api/v1/ready")
def ready() -> dict[str, str]:
    return {"status": "ready"}
