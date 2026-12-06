"""Transport-level refusals raised by controllers and settled at the edge."""

CORRUPT_DETAIL = "corrupt or unsupported upload"
BUDGET_DETAIL = "the processing budget was exceeded"


class TransportRejection(Exception):
    def __init__(self, reason: str, status_code: int, detail: str) -> None:
        super().__init__(detail)
        self.reason = reason
        self.status_code = status_code
        self.detail = detail
