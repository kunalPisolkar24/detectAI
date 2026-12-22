"""Grouped construction inputs for the ONNX model loader adapter."""

from collections.abc import Mapping, Sequence
from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class OnnxModelLoaderDependencies:
    providers: Sequence[str]
    ceilings: Mapping[str, int]
    intra_op_threads: int = 0
