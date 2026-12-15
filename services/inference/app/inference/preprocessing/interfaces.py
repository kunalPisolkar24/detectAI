"""The tokenizer port the preparation plane codes against."""

from typing import Protocol

from .types import Encoding


class Tokenizer(Protocol):
    """The tokenizer surface the plane needs; nothing else."""

    cls_token_id: int
    sep_token_id: int
    pad_token_id: int
    special_token_count: int

    def encode(self, text: str) -> Encoding:
        """Token IDs without special tokens, plus each token's character span."""
        ...
