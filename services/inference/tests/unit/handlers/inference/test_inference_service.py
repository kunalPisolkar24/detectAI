"""The RPC handlers: primitives in, domain results out, failures propagated."""

import asyncio
from typing import cast

import pytest

from app.handlers.inference import inference_service
from app.handlers.inference.inputs import InferenceServiceDependencies
from app.inference.engine import Engine
from app.inference.errors import UnknownModelError
from app.inference.inputs import (
    AnalysisDependencies,
    AnalyzeDocumentInput,
    BuildRuntimeInput,
)
from app.inference.interfaces import DocumentAnalyzer
from app.inference.preprocessing import (
    DocumentPreprocessor,
    Encoding,
    PreprocessingDependencies,
    Tokenizer,
)
from app.inference.runtime import build_runtime
from app.inference.service import DocumentAnalysis
from app.inference.types import AnalysisFinished, AnalysisStarted
from app.observability import NullObservability
from app.observability.interfaces import Observability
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
        PreprocessingDependencies(
            tokenizer=cast(Tokenizer, cast(object, StubTokenizer())),
            chunk_token_limit=64,
            model_max_sequence_length=512,
            max_text_chars=1_000_000,
        )
    )
    runtimes = {
        "spark": build_runtime(
            BuildRuntimeInput(
                key="spark",
                preprocessor=preprocessor,
                engine=cast(Engine, cast(object, engine)),
                batch_size=8,
                max_inflight=2,
            )
        )
    }
    return DocumentAnalysis(
        AnalysisDependencies(
            runtimes=runtimes,
            threshold=0.5,
            observability=observability or NullObservability(),
        )
    )


def _deps(
    analysis: DocumentAnalyzer, observability: Observability | None = None
) -> InferenceServiceDependencies:
    return InferenceServiceDependencies(
        analysis=analysis, observability=observability or NullObservability()
    )


def _text(words: int) -> str:
    return " ".join(f"word{index}" for index in range(words))


def test_detect_returns_the_verdict() -> None:
    async def scenario() -> None:
        verdict = await inference_service.detect(
            _deps(_analysis()), AnalyzeDocumentInput(text=_text(10), model_id="spark")
        )

        assert verdict.is_ai_generated is True
        assert verdict.ai_probability == 0.75
        assert len(verdict.spans) == 1

    asyncio.run(scenario())


def test_an_unknown_model_raises() -> None:
    async def scenario() -> None:
        with pytest.raises(UnknownModelError, match="nope is not served"):
            await inference_service.detect(
                _deps(_analysis()),
                AnalyzeDocumentInput(text=_text(10), model_id="nope"),
            )

    asyncio.run(scenario())


def test_a_broken_engine_propagates() -> None:
    async def scenario() -> None:
        with pytest.raises(RuntimeError, match="the graph is broken"):
            await inference_service.detect(
                _deps(_analysis(failing=True)),
                AnalyzeDocumentInput(text=_text(10), model_id="spark"),
            )

    asyncio.run(scenario())


def test_analyze_yields_the_domain_events() -> None:
    async def scenario() -> None:
        events = [
            event
            async for event in inference_service.analyze_document(
                _deps(_analysis()),
                AnalyzeDocumentInput(text=_text(130), model_id="spark"),
            )
        ]

        assert isinstance(events[0], AnalysisStarted)
        assert isinstance(events[-1], AnalysisFinished)
        assert events[-1].verdict.ai_probability == 0.75

    asyncio.run(scenario())


class CancellingAnalysis:
    """A client that walked away mid-request."""

    async def analyze(self, analyze_input: AnalyzeDocumentInput) -> None:
        raise asyncio.CancelledError

    async def stream(self, analyze_input: AnalyzeDocumentInput):
        yield AnalysisStarted(total_chars=len(analyze_input.text), total_chunks=1)
        raise asyncio.CancelledError


def test_a_disconnect_on_detect_is_marked_failed_and_propagates() -> None:
    seam = RecordingObservability()
    analysis = cast(DocumentAnalyzer, cast(object, CancellingAnalysis()))

    with pytest.raises(asyncio.CancelledError):
        asyncio.run(
            inference_service.detect(
                _deps(analysis, seam), AnalyzeDocumentInput(text="x", model_id="spark")
            )
        )

    assert seam.failures == ["CANCELLED"]


def test_a_disconnect_on_the_stream_is_marked_failed_and_propagates() -> None:
    seam = RecordingObservability()
    analysis = cast(DocumentAnalyzer, cast(object, CancellingAnalysis()))

    async def scenario() -> None:
        events = inference_service.analyze_document(
            _deps(analysis, seam), AnalyzeDocumentInput(text="x", model_id="spark")
        )
        await events.__anext__()
        with pytest.raises(asyncio.CancelledError):
            await events.__anext__()

    asyncio.run(scenario())

    assert seam.failures == ["CANCELLED"]
