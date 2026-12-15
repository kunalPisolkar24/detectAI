"""The preparation facade: admission, tokenization and windowing for one model."""

from bisect import bisect_left

from .constants import (
    BLANK_CHARS,
    MIN_SEQUENCE_LENGTH,
    SENTENCE_END_CHARS,
    SPECIAL_TOKEN_COUNT,
)
from .errors import InvalidDocument
from .inputs import PreprocessingDependencies
from .types import Chunk, Encoding, PreparedDocument


class DocumentPreprocessor:
    """Admission, tokenization and windowing for one model."""

    def __init__(self, deps: PreprocessingDependencies) -> None:
        tokenizer = deps.tokenizer
        chunk_token_overlap = deps.chunk_token_overlap
        self._tokenizer = tokenizer
        self._chunk_token_limit = deps.chunk_token_limit
        self._model_max_sequence_length = deps.model_max_sequence_length
        self._max_text_chars = deps.max_text_chars
        self._chunk_token_overlap = chunk_token_overlap
        if tokenizer.special_token_count != SPECIAL_TOKEN_COUNT:
            raise ValueError(
                f"the tokenizer adds {tokenizer.special_token_count} special tokens; "
                f"a chunk is [CLS] ... [SEP], so exactly {SPECIAL_TOKEN_COUNT} are needed"
            )
        window = min(deps.chunk_token_limit, deps.model_max_sequence_length)
        if window < MIN_SEQUENCE_LENGTH:
            raise ValueError(
                f"the chunk window is {window} tokens; at least {MIN_SEQUENCE_LENGTH} are needed"
            )
        self._window_tokens = window
        self._content_tokens = (
            window - tokenizer.special_token_count - chunk_token_overlap
        )
        if self._content_tokens < 1:
            raise ValueError(
                f"the chunk window is {window} tokens and the tokenizer adds "
                f"{tokenizer.special_token_count} special ones; an overlap of "
                f"{chunk_token_overlap} leaves no room for content "
                f"(at most {window - tokenizer.special_token_count - 1} is usable)"
            )

    @property
    def window_tokens(self) -> int:
        """The sequence length one chunk occupies in the model, special tokens included."""
        return self._window_tokens

    def prepare(self, text: str) -> PreparedDocument:
        """Admit the submission, tokenize it once, and window it."""
        self._admit(text)
        encoding = self._tokenizer.encode(text)
        if not encoding.ids:
            raise InvalidDocument("the submission carries no analysable text")
        return PreparedDocument(
            total_chars=len(text),
            total_tokens=len(encoding.ids),
            chunks=self.split(text, encoding),
        )

    def split(self, text: str, encoding: Encoding) -> tuple[Chunk, ...]:
        """Cut the token stream at soft boundaries into non-overlapping scored regions."""
        ids = encoding.ids
        offsets = encoding.offsets
        if not ids:
            return ()
        cuts = self._cut_points(text, offsets)
        chunks: list[Chunk] = []
        start = 0
        while start < len(ids):
            end = min(start + self._content_tokens, len(ids))
            if end < len(ids):
                aligned = self._aligned_cut(cuts, start, end)
                if aligned is not None:
                    end = aligned + 1
            context = ids[max(0, start - self._chunk_token_overlap) : start]
            chunks.append(
                Chunk(
                    index=len(chunks),
                    token_ids=(
                        self._tokenizer.cls_token_id,
                        *context,
                        *ids[start:end],
                        self._tokenizer.sep_token_id,
                    ),
                    context_tokens=len(context),
                    scored_tokens=end - start,
                    char_start=offsets[start][0],
                    char_end=offsets[end - 1][1],
                )
            )
            start = end
        return tuple(chunks)

    def _admit(self, text: str) -> None:
        """Reject what cannot be analysed; the text itself is never rewritten."""
        if not isinstance(text, str):
            raise InvalidDocument("the submission is not text")
        if not text.strip() or not text.strip(BLANK_CHARS):
            raise InvalidDocument("the submission carries no analysable text")
        if len(text) > self._max_text_chars:
            raise InvalidDocument(
                f"the submission is {len(text)} characters; "
                f"the bound is {self._max_text_chars}"
            )

    def _cut_points(
        self, text: str, offsets: tuple[tuple[int, int], ...]
    ) -> tuple[int, ...]:
        """The token indices a cut may follow: a sentence end, or the line break before the next token."""
        cuts: list[int] = []
        for index, (start, end) in enumerate(offsets):
            if end > start and text[end - 1] in SENTENCE_END_CHARS:
                cuts.append(index)
            elif index + 1 < len(offsets):
                following = offsets[index + 1][0]
                if following < len(text) and text[following] == "\n":
                    cuts.append(index)
        return tuple(cuts)

    def _aligned_cut(self, cuts: tuple[int, ...], start: int, end: int) -> int | None:
        """The last cut inside the window, but only when it lands in the window's upper half."""
        position = bisect_left(cuts, end) - 1
        if position < 0:
            return None
        cut = cuts[position]
        if cut < start or cut - start < self._content_tokens // 2:
            return None
        return cut
