from google.protobuf.internal import containers as _containers
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class DetectRequest(_message.Message):
    __slots__ = ("text", "model_id")
    TEXT_FIELD_NUMBER: _ClassVar[int]
    MODEL_ID_FIELD_NUMBER: _ClassVar[int]
    text: str
    model_id: str
    def __init__(self, text: _Optional[str] = ..., model_id: _Optional[str] = ...) -> None: ...

class AnalyzeDocumentRequest(_message.Message):
    __slots__ = ("text", "model_id")
    TEXT_FIELD_NUMBER: _ClassVar[int]
    MODEL_ID_FIELD_NUMBER: _ClassVar[int]
    text: str
    model_id: str
    def __init__(self, text: _Optional[str] = ..., model_id: _Optional[str] = ...) -> None: ...

class AnalyzeDocumentStarted(_message.Message):
    __slots__ = ("total_chars", "total_chunks")
    TOTAL_CHARS_FIELD_NUMBER: _ClassVar[int]
    TOTAL_CHUNKS_FIELD_NUMBER: _ClassVar[int]
    total_chars: int
    total_chunks: int
    def __init__(self, total_chars: _Optional[int] = ..., total_chunks: _Optional[int] = ...) -> None: ...

class AnalyzeDocumentProgress(_message.Message):
    __slots__ = ("processed_chunks", "total_chunks")
    PROCESSED_CHUNKS_FIELD_NUMBER: _ClassVar[int]
    TOTAL_CHUNKS_FIELD_NUMBER: _ClassVar[int]
    processed_chunks: int
    total_chunks: int
    def __init__(self, processed_chunks: _Optional[int] = ..., total_chunks: _Optional[int] = ...) -> None: ...

class AnalyzeDocumentEvent(_message.Message):
    __slots__ = ("started", "progress", "result")
    STARTED_FIELD_NUMBER: _ClassVar[int]
    PROGRESS_FIELD_NUMBER: _ClassVar[int]
    RESULT_FIELD_NUMBER: _ClassVar[int]
    started: AnalyzeDocumentStarted
    progress: AnalyzeDocumentProgress
    result: DetectionResult
    def __init__(self, started: _Optional[_Union[AnalyzeDocumentStarted, _Mapping]] = ..., progress: _Optional[_Union[AnalyzeDocumentProgress, _Mapping]] = ..., result: _Optional[_Union[DetectionResult, _Mapping]] = ...) -> None: ...

class HighlightSpan(_message.Message):
    __slots__ = ("char_start", "char_end", "ai_confidence")
    CHAR_START_FIELD_NUMBER: _ClassVar[int]
    CHAR_END_FIELD_NUMBER: _ClassVar[int]
    AI_CONFIDENCE_FIELD_NUMBER: _ClassVar[int]
    char_start: int
    char_end: int
    ai_confidence: float
    def __init__(self, char_start: _Optional[int] = ..., char_end: _Optional[int] = ..., ai_confidence: _Optional[float] = ...) -> None: ...

class DetectionResult(_message.Message):
    __slots__ = ("model_id", "is_ai_generated", "confidence_score", "ai_confidence", "human_confidence", "highlight_spans")
    MODEL_ID_FIELD_NUMBER: _ClassVar[int]
    IS_AI_GENERATED_FIELD_NUMBER: _ClassVar[int]
    CONFIDENCE_SCORE_FIELD_NUMBER: _ClassVar[int]
    AI_CONFIDENCE_FIELD_NUMBER: _ClassVar[int]
    HUMAN_CONFIDENCE_FIELD_NUMBER: _ClassVar[int]
    HIGHLIGHT_SPANS_FIELD_NUMBER: _ClassVar[int]
    model_id: str
    is_ai_generated: bool
    confidence_score: float
    ai_confidence: float
    human_confidence: float
    highlight_spans: _containers.RepeatedCompositeFieldContainer[HighlightSpan]
    def __init__(self, model_id: _Optional[str] = ..., is_ai_generated: bool = ..., confidence_score: _Optional[float] = ..., ai_confidence: _Optional[float] = ..., human_confidence: _Optional[float] = ..., highlight_spans: _Optional[_Iterable[_Union[HighlightSpan, _Mapping]]] = ...) -> None: ...
