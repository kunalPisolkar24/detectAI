"""The ONNX Runtime loader: offline session and tokenizer builds from pulled artifacts."""

import json
import time
from collections.abc import Mapping
from pathlib import Path
from typing import Any

import onnxruntime as ort
import structlog
from transformers import AutoTokenizer

from ...errors import ModelLoadError
from ..inputs import OnnxModelLoaderDependencies
from ..types import LoadedModel
from .constants import ONNX_MODEL_FILENAME, TOKENIZER_CONFIG_FILENAME

logger = structlog.get_logger(__name__)


class OnnxModelLoader:
    """Satisfies ModelLoader structurally; the only module that imports onnxruntime and transformers."""

    def __init__(self, deps: OnnxModelLoaderDependencies) -> None:
        self._providers = list(deps.providers)
        self._ceilings = dict(deps.ceilings)
        self._intra_op_threads = deps.intra_op_threads

    def load_all(self, artifacts: Mapping[str, Path]) -> Mapping[str, LoadedModel]:
        """Every key resolved to a runtime pair, walked sorted; the first failure aborts."""
        started = time.perf_counter()
        logger.info("model loading: ensuring", models=", ".join(sorted(artifacts)))

        loaded: dict[str, LoadedModel] = {}
        for key in sorted(artifacts):
            loaded[key] = self._load(key, artifacts[key])

        logger.info("model loading: ready", seconds=time.perf_counter() - started)
        return loaded

    def _load(self, key: str, path: Path) -> LoadedModel:
        """Build the session and the tokenizer, read the ceiling, verify the providers, and pair them."""
        started = time.perf_counter()
        try:
            session = self._session(path)
            tokenizer = self._tokenizer(path)
        except Exception as error:
            raise ModelLoadError(f"{key}: load failed from {path}: {error}") from error
        max_sequence_length = self._max_sequence_length(key, path)
        providers = self._check_effective_providers(key, session)
        logger.info("model loaded", model=key, seconds=time.perf_counter() - started)
        return LoadedModel(
            key=key,
            session=session,
            tokenizer=tokenizer,
            max_sequence_length=max_sequence_length,
            providers=providers,
        )

    def _max_sequence_length(self, key: str, path: Path) -> int:
        """The configured ceiling, checked against the length the artifact declares."""
        ceiling = self._ceilings.get(key)
        if ceiling is None:
            raise ModelLoadError(f"{key}: no sequence ceiling is configured")
        declared = self._declared_length(key, path)
        if declared is not None and ceiling > declared:
            raise ModelLoadError(
                f"{key}: the configured ceiling is {ceiling} tokens; the artifact "
                f"was built for {declared}"
            )
        return ceiling

    def _declared_length(self, key: str, path: Path) -> int | None:
        """The length the artifact says it was trained at, when it says one at all.

        The position-embedding ceiling is not this: it says how long the model
        could go, not how long it was built to score.
        """
        config_path = path / TOKENIZER_CONFIG_FILENAME
        try:
            config = json.loads(config_path.read_text(encoding="utf-8"))
        except (OSError, ValueError) as error:
            raise ModelLoadError(
                f"{key}: unreadable {TOKENIZER_CONFIG_FILENAME} in {path}: {error}"
            ) from error
        if not isinstance(config, dict):
            raise ModelLoadError(
                f"{key}: {TOKENIZER_CONFIG_FILENAME} in {path} is not an object"
            )
        declared = config.get("max_length")
        if isinstance(declared, bool) or not isinstance(declared, int) or declared <= 0:
            return None
        return declared

    def _session(self, path: Path) -> Any:
        """One InferenceSession from model.onnx; session options are never shared."""
        options = ort.SessionOptions()
        if self._intra_op_threads > 0:
            options.intra_op_num_threads = self._intra_op_threads
        return ort.InferenceSession(
            str(path / ONNX_MODEL_FILENAME),
            sess_options=options,
            providers=self._providers,
        )

    def _tokenizer(self, path: Path) -> Any:
        """The HF tokenizer from the artifact dir; strictly offline, never the hub."""
        return AutoTokenizer.from_pretrained(str(path), local_files_only=True)

    def _check_effective_providers(self, key: str, session: Any) -> tuple[str, ...]:
        """The requested provider must be effective, or the boot fails.

        A silent fallback to the CPU is a silent slowdown that reports itself
        as healthy in every dashboard. A partial fallback - some nodes still
        on the CPU inside a working session - is the graph's own shape and not
        this check's business.
        """
        # Compared by missing, never equality: ORT appends CPU as a fallback tail.
        effective = list(session.get_providers())
        missing = [name for name in self._providers if name not in effective]
        if missing:
            raise ModelLoadError(
                f"{key}: the requested provider(s) {', '.join(missing)} are not "
                f"effective; the session offers {', '.join(effective)}"
            )
        logger.info("model providers", model=key, providers=", ".join(effective))
        return tuple(effective)
