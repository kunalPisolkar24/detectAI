from . import detection_pb2 as _detection_pb2
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Mapping as _Mapping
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
    result: _detection_pb2.DetectionResult
    def __init__(self, started: _Optional[_Union[AnalyzeDocumentStarted, _Mapping]] = ..., progress: _Optional[_Union[AnalyzeDocumentProgress, _Mapping]] = ..., result: _Optional[_Union[_detection_pb2.DetectionResult, _Mapping]] = ...) -> None: ...
