"""Grouped construction inputs for the preparation service."""

from dataclasses import dataclass

from .interfaces import Tokenizer


@dataclass(frozen=True, slots=True)
class PreprocessingDependencies:
    tokenizer: Tokenizer
    chunk_token_limit: int
    model_max_sequence_length: int
    max_text_chars: int
    chunk_token_overlap: int = 0
