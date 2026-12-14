"""The RPC handlers: primitives in, domain results out, failures propagated."""

import asyncio
from typing import cast

import pytest

from app.handlers.inference import inference_service
from app.inference.analysis import (
    AnalysisFinished,
    AnalysisStarted,
    DocumentAnalysis,
)
from app.inference.engine import Engine
from app.inference.errors import UnknownModelError
from app.inference.preprocessing import DocumentPreprocessor, Encoding, Tokenizer
from app.inference.runtime import build_runtime
from app.observability import NullObservability
from app.observability.contract import Observability
from tests.support.observability import RecordingObservability


class StubTokenizer:
    """Satisfies the Tokenizer port: the attributes and the one call preparation reads."""

    cls_token_id = 50281
    sep_token_id = 50282
    pad_token_id = 50283
    special_token_count = 2

    def encode(self, text: str) -> Encoding:
        """One token per word, the space before a word inside its span."""
        offsets: list[tuple[int, int]] = []
        ids: list[int] = []
        cursor = 0
        for index, word in enumerate(text.split()):
            end = cursor + len(word) + (1 if index else 0)
            offsets.append((cursor, end))
            ids.append(1000 + index)
            cursor = end
        return Encoding(ids=tuple(ids), offsets=tuple(offsets))


class StubEngine:
    """Scores every chunk alike."""

    def __init__(self, probability: float = 0.75) -> None:
        self._probability = probability

    def score(self, sequences: list[list[int]]) -> tuple[float, ...]:
        return tuple(self._probability for _ in sequences)

    def warmup(self, sequence_length: int) -> None:
        return None


class FailingEngine(StubEngine):
    """A session that breaks mid-document."""

    def score(self, sequences: list[list[int]]) -> tuple[float, ...]:
        raise RuntimeError("the graph is broken")


def _analysis(
    probability: float = 0.75,
    failing: bool = False,
    observability: Observability | None = None,
) -> DocumentAnalysis:
    engine = FailingEngine() if failing else StubEngine(probability=probability)
    preprocessor = DocumentPreprocessor(
        tokenizer=cast(Tokenizer, cast(object, StubTokenizer())),
        chunk_token_limit=64,
        model_max_sequence_length=512,
        max_text_chars=1_000_000,
    )
    runtimes = {
        "spark": build_runtime(
            key="spark",
            preprocessor=preprocessor,
            engine=cast(Engine, cast(object, engine)),
            batch_size=8,
            max_inflight=2,
        )
    }
    return DocumentAnalysis(
        runtimes, threshold=0.5, observability=observability or NullObservability()
    )


def _text(words: int) -> str:
    return " ".join(f"word{index}" for index in range(words))


def test_detect_returns_the_verdict() -> None:
    async def scenario() -> None:
        verdict = await inference_service.detect(_analysis(), NullObservability(), _text(10), "spark")

        assert verdict.is_ai_generated is True
        assert verdict.ai_probability == 0.75
        assert len(verdict.spans) == 1

    asyncio.run(scenario())


def test_an_unknown_model_raises() -> None:
    async def scenario() -> None:
        with pytest.raises(UnknownModelError, match="nope is not served"):
            await inference_service.detect(_analysis(), NullObservability(), _text(10), "nope")

    asyncio.run(scenario())


def test_a_broken_engine_propagates() -> None:
    async def scenario() -> None:
        with pytest.raises(RuntimeError, match="the graph is broken"):
            await inference_service.detect(_analysis(failing=True), NullObservability(), _text(10), "spark")

    asyncio.run(scenario())


def test_analyze_yields_the_domain_events() -> None:
    async def scenario() -> None:
        events = [
            event
            async for event in inference_service.analyze_document(
                _analysis(), NullObservability(), _text(130), "spark"
            )
        ]

        assert isinstance(events[0], AnalysisStarted)
        assert isinstance(events[-1], AnalysisFinished)
        assert events[-1].verdict.ai_probability == 0.75

    asyncio.run(scenario())


class CancellingAnalysis:
    """A client that walked away mid-request."""

    async def analyze(self, text: str, model_id: str) -> None:
        raise asyncio.CancelledError

    async def stream(self, text: str, model_id: str):
        yield AnalysisStarted(total_chars=len(text), total_chunks=1)
        raise asyncio.CancelledError


def test_a_disconnect_on_detect_is_marked_failed_and_propagates() -> None:
    seam = RecordingObservability()
    analysis = cast(DocumentAnalysis, cast(object, CancellingAnalysis()))

    with pytest.raises(asyncio.CancelledError):
        asyncio.run(inference_service.detect(analysis, seam, "x", "spark"))

    assert seam.failures == ["CANCELLED"]


def test_a_disconnect_on_the_stream_is_marked_failed_and_propagates() -> None:
    seam = RecordingObservability()
    analysis = cast(DocumentAnalysis, cast(object, CancellingAnalysis()))

    async def scenario() -> None:
        events = inference_service.analyze_document(analysis, seam, "x", "spark")
        await events.__anext__()
        with pytest.raises(asyncio.CancelledError):
            await events.__anext__()

    asyncio.run(scenario())

    assert seam.failures == ["CANCELLED"]
