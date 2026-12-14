"""Plane coordinates and fetch remedies."""

DOTENV_PATH_VAR = "DOTENV_PATH"
SSM_PREFIX = "/detectai/document-parser/"
SECRET_NAME = "detectai/document-parser/secrets"

DOTENV_FETCH_FIX = "create it with make env (copies infra/environments/.env.example) or point the path at the right plane"
PLANE_FETCH_FIX = "apply the plane it reads (make secrets-apply) and check the runtime role"
