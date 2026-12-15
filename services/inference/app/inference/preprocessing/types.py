"""The preparation vocabulary: the encoding, the chunk, and the prepared document."""

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class Encoding:
    """A tokenized document: the content tokens and where each one sits in the text."""

    ids: tuple[int, ...]
    offsets: tuple[tuple[int, int], ...]


@dataclass(frozen=True, slots=True)
class Chunk:
    """One analysable window: the token IDs to feed the model and the text span they came from."""

    index: int
    token_ids: tuple[int, ...]  # includes [CLS] ... [SEP]; may carry a context prefix
    context_tokens: int  # leading tokens that are context, not scored
    scored_tokens: int  # the region's own tokens: the weight aggregation uses
    char_start: int  # Unicode scalar offset into the request text
    char_end: int

    @property
    def token_count(self) -> int:
        """The sequence length the model sees, special tokens included."""
        return len(self.token_ids)


@dataclass(frozen=True, slots=True)
class PreparedDocument:
    """One prepared submission: the document's totals, plus the chunks it was windowed into."""

    total_chars: int
    total_tokens: int
    chunks: tuple[Chunk, ...]
