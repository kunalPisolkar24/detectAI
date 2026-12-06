"""The route surface stays declarative: versioned paths, one key guard."""

from types import SimpleNamespace

from fastapi import FastAPI
from fastapi.testclient import TestClient

from app.api import api_router


def _app() -> FastAPI:
    app = FastAPI()
    app.include_router(api_router)
    app.state.settings = SimpleNamespace(api_key="unit-test-key-000001")
    return app


def test_the_composed_router_publishes_only_the_versioned_paths() -> None:
    with TestClient(_app()) as client:
        assert sorted(client.app.openapi()["paths"]) == [
            "/api/v1/extract",
            "/api/v1/health",
            "/api/v1/ready",
        ]
        assert client.get("/v1/extract").status_code == 404


def test_the_extract_route_carries_the_key_guard() -> None:
    with TestClient(_app()) as client:
        assert client.post("/api/v1/extract").status_code == 401
        assert client.get("/api/v1/health").json() == {"status": "ok"}
