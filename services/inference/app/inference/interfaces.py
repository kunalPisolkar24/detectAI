"""The analysis seam the handlers and the boot code against."""

from collections.abc import AsyncGenerator
from typing import Protocol

from .inputs import AnalyzeDocumentInput
from .postprocessing.types import DocumentVerdict
from .types import AnalysisEvent


class DocumentAnalyzer(Protocol):
    """One document in: one verdict out, unary or streamed."""

    async def analyze(self, analyze_input: AnalyzeDocumentInput) -> DocumentVerdict:
        """One verdict for one document: the same work the stream reports."""
        ...

    def stream(
        self, analyze_input: AnalyzeDocumentInput
    ) -> AsyncGenerator[AnalysisEvent, None]:
        """The document's events: started, progress as the chunks land, then the verdict."""
        ...

    def begin_draining(self) -> None:
        """Stop admitting documents; the ones in flight finish."""
        ...
