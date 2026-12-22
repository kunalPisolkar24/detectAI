"""The hub-backed artifact store: per-file pulls with progress logs and typed failures."""

import time
from pathlib import Path
from typing import Any

import structlog
from huggingface_hub import hf_hub_download
from huggingface_hub.errors import (
    EntryNotFoundError,
    HfHubHTTPError,
    OfflineModeIsEnabled,
)
from huggingface_hub.file_download import read_download_metadata
from huggingface_hub.utils import disable_progress_bars

from ...errors import ArtifactPullError, MissingArtifact
from ..types import ModelSpec
from .constants import PERMANENT_ERRNOS, PULL_ATTEMPTS, TRANSIENT_WORDS

logger = structlog.get_logger(__name__)


class HuggingFaceStore:
    """Satisfies ArtifactStore structurally; hub failures surface only as the typed vocabulary."""

    def __init__(self, root: Path, token: str | None) -> None:
        # Resolved once: every path the store hands out is absolute, so no
        # later working-directory change can move the artifacts under it.
        self._root = Path(root).expanduser().resolve()
        self._token = token

    def locate(self, spec: ModelSpec) -> Path:
        """Offline resolve at the pinned revision; raises MissingArtifact on a miss."""
        for filename in spec.files:
            self._verify_cached(spec, filename)
        return self._artifact_dir(spec)

    def _verify_cached(self, spec: ModelSpec, filename: str) -> None:
        """The file must be cached, and it must carry the pinned revision.

        The hub hands back a cached file even when it belongs to another
        commit, so a volume that outlived a revision bump would otherwise keep
        serving the old build under the new pin.
        """
        metadata = read_download_metadata(self._root / spec.key, filename)
        if metadata is None:
            raise MissingArtifact(
                f"{spec.key} is not present locally at {spec.revision}: "
                f"{filename} is not cached"
            )
        if metadata.commit_hash != spec.revision:
            raise MissingArtifact(
                f"{spec.key} is not present locally at {spec.revision}: "
                f"{filename} belongs to another revision"
            )

    def pull(self, spec: ModelSpec) -> Path:
        """Fetch the spec's files with retries and progress logs; returns the local artifact dir."""
        # The store logs its own progress; the hub's bars would only duplicate it.
        disable_progress_bars()
        started = time.perf_counter()
        logger.info(
            "pulling model files",
            model=spec.key,
            files=len(spec.files),
            repo=spec.repo,
            revision=spec.revision,
        )
        self._root.mkdir(parents=True, exist_ok=True)
        for index, filename in enumerate(spec.files, start=1):
            self._pull_file(spec, filename, index)
        logger.info(
            "pull complete", model=spec.key, seconds=time.perf_counter() - started
        )
        return self._artifact_dir(spec)

    def _pull_file(self, spec: ModelSpec, filename: str, index: int) -> None:
        for attempt in range(1, PULL_ATTEMPTS + 1):
            try:
                self._download(spec, filename, local_files_only=False)
            except Exception as error:
                if not self._is_transient(error) or attempt == PULL_ATTEMPTS:
                    raise ArtifactPullError(
                        f"{spec.key}: {filename} failed after {attempt} attempt(s): {error}"
                    ) from error
                backoff = attempt
                logger.warning(
                    "pull retrying",
                    model=spec.key,
                    file=filename,
                    backoff_seconds=backoff,
                    attempt=attempt,
                    max_attempts=PULL_ATTEMPTS,
                    error=str(error),
                )
                time.sleep(backoff)
            else:
                logger.info(
                    "pull file done",
                    model=spec.key,
                    index=index,
                    total=len(spec.files),
                    file=filename,
                )
                return

    def _download(self, spec: ModelSpec, filename: str, local_files_only: bool) -> str:
        token_kwargs: dict[str, Any] = {"token": self._token} if self._token else {}
        return hf_hub_download(
            repo_id=spec.repo,
            filename=filename,
            revision=spec.revision,
            local_dir=self._root / spec.key,
            local_files_only=local_files_only,
            **token_kwargs,
        )

    def _artifact_dir(self, spec: ModelSpec) -> Path:
        return self._root / spec.key / spec.artifact_dir

    def _is_transient(self, error: Exception) -> bool:
        """Auth, offline mode, and missing artifacts are permanent; disk-full dies loud; network retries."""
        if isinstance(error, (OfflineModeIsEnabled, EntryNotFoundError)):
            return False
        if isinstance(error, HfHubHTTPError):
            status = getattr(getattr(error, "response", None), "status_code", None)
            return status is not None and status not in (401, 403, 404)
        name = type(error).__name__.lower()
        if any(word in name for word in TRANSIENT_WORDS):
            return True
        if isinstance(error, OSError):
            return error.errno not in PERMANENT_ERRNOS
        return any(word in str(error).lower() for word in TRANSIENT_WORDS)
