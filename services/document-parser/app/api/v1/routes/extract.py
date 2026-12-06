"""The extract route."""

from fastapi import APIRouter

from ....handlers.extract import extract as extract_controller

router = APIRouter()
router.add_api_route("/extract", extract_controller, methods=["POST"], response_model=None)
