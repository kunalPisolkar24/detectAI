"""Grouped construction inputs for the ONNX engine adapter."""

from dataclasses import dataclass
from typing import Any


@dataclass(frozen=True, slots=True)
class OnnxEngineDependencies:
    session: Any
    pad_token_id: int
    max_sequence_length: int
    batch_size: int
