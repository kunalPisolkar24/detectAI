from google.protobuf.internal import containers as _containers
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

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
