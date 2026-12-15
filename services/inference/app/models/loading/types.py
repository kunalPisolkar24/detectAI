"""The load result: one model's pulled identity plus its runtime pair."""

from dataclasses import dataclass
from typing import Any


@dataclass(frozen=True, slots=True)
class LoadedModel:
    """One model's load result: the pulled identity plus the runtime pair the serving slice consumes."""

    key: str
    session: Any
    tokenizer: Any
    max_sequence_length: int
    # The execution providers the session actually runs on, in preference order:
    # the first one is the active provider the serving slice reports.
    providers: tuple[str, ...] = ()
