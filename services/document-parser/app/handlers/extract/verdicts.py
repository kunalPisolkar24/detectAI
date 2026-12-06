"""Pipeline verdicts become HTTP without changing what the pipeline recorded."""

from fastapi import HTTPException, status

from ...processing import (
    BudgetExhaustedError,
    CorruptDocumentError,
    DocumentProcessingService,
    ProcessedDocument,
    TooLargeError,
    UnreadableDocumentError,
    UnsupportedTypeError,
)
from ...transport import BUDGET_DETAIL, CORRUPT_DETAIL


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
        raise HTTPException(status_code=status.HTTP_504_GATEWAY_TIMEOUT, detail=BUDGET_DETAIL)
    except UnreadableDocumentError:
        raise HTTPException(status_code=status.HTTP_422_UNPROCESSABLE_CONTENT, detail=CORRUPT_DETAIL)
