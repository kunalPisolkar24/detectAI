"""Plane coordinates and fetch remedies."""

DOTENV_PATH_VAR = "DOTENV_PATH"
SSM_PREFIX = "/detectai/inference/"
SECRET_NAME = "detectai/inference/secrets"

DOTENV_FETCH_FIX = "create it with make env (copies infra/environments/.env.example) or point the path at the right plane"
PLANE_FETCH_FIX = (
    "apply the plane it reads (from tools/orbit: "
    "go run ./cmd/orbit apply --plane <plane> inference-secrets) and check the runtime role"
)
