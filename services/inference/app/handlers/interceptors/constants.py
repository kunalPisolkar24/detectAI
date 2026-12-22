"""gRPC-edge guard constants."""

HEALTH_METHODS = frozenset(
    {
        "/grpc.health.v1.Health/Check",
        "/grpc.health.v1.Health/Watch",
    }
)

API_KEY_HEADER_NAME = "x-api-key"
DENY_DETAIL = "Missing or invalid API key"
