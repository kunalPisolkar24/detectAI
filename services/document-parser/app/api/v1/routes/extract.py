"""The extract route."""

from fastapi import APIRouter, Depends

from ....handlers.auth import api_key_auth
from ....handlers.extract import extract as extract_controller

router = APIRouter()
router.add_api_route(
    "/extract",
    extract_controller,
    methods=["POST"],
    dependencies=[Depends(api_key_auth)],
    response_model=None,
)
