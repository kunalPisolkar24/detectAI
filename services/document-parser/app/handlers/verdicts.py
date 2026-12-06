"""Pipeline verdicts become HTTP without changing what the pipeline recorded."""

from fastapi import HTTPException, status

from ..processing import (
    BudgetExhaustedError,
    CorruptDocumentError,
    DocumentProcessingService,
    ProcessedDocument,
    TooLargeError,
    UnreadableDocumentError,
    UnsupportedTypeError,
)

CORRUPT_DETAIL = "corrupt or unsupported upload"
_BUDGET_DETAIL = "the processing budget was exceeded"


def oversized_body(bound: int) -> HTTPException:
    return HTTPException(
        status_code=status.HTTP_413_CONTENT_TOO_LARGE,
        detail=f"the request body exceeds the {bound}-byte upload limit",
    )


def malformed_upload() -> HTTPException:
    return HTTPException(status_code=status.HTTP_422_UNPROCESSABLE_CONTENT, detail=CORRUPT_DETAIL)


def process(service: DocumentProcessingService, document: bytes) -> ProcessedDocument:
    try:
        return service.process(document)
    except UnsupportedTypeError as verdict:
        raise HTTPException(
            status_code=status.HTTP_415_UNSUPPORTED_MEDIA_TYPE, detail=str(verdict)
        ) from verdict
    except TooLargeError as verdict:
        raise HTTPException(
            status_code=status.HTTP_413_CONTENT_TOO_LARGE, detail=str(verdict)
        ) from verdict
    except CorruptDocumentError:
        raise HTTPException(status_code=status.HTTP_422_UNPROCESSABLE_CONTENT, detail=CORRUPT_DETAIL)
    except BudgetExhaustedError:
        raise HTTPException(status_code=status.HTTP_504_GATEWAY_TIMEOUT, detail=_BUDGET_DETAIL)
    except UnreadableDocumentError:
        raise HTTPException(status_code=status.HTTP_422_UNPROCESSABLE_CONTENT, detail=CORRUPT_DETAIL)
