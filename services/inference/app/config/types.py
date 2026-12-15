"""The deployment environment vocabulary and one model's knobs."""

from dataclasses import dataclass
from enum import StrEnum


class DeploymentEnvironment(StrEnum):
    DEV = "dev"
    PROD = "prod"


@dataclass(frozen=True, slots=True)
class ModelSettings:
    """One model's knobs: the pull identity, the batch width, the sequence ceiling."""

    key: str
    repo: str
    revision: str
    artifact_dir: str
    max_sequence_length: int
    batch_size: int | None
