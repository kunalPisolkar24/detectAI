"""The postprocessing slice: the aggregation of scored regions into one verdict."""

from .aggregation import VerdictAggregator
from .errors import PostprocessingError
from .types import DocumentVerdict, HighlightSpan, ScoredRegion

__all__ = [
    "DocumentVerdict",
    "HighlightSpan",
    "PostprocessingError",
    "ScoredRegion",
    "VerdictAggregator",
]
