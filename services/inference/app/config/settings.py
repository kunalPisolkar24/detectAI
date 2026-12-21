"""The typed boot contract, resolved once from a config plane."""

import os
from typing import cast

from pydantic import (
    BaseModel,
    ConfigDict,
    Field,
    ValidationInfo,
    field_validator,
    model_validator,
)

from .constants import (
    AI_DETECTION_THRESHOLD_DEFAULT,
    API_KEY_MIN_LENGTH,
    CHUNK_TOKEN_LIMIT_DEFAULT,
    CHUNK_TOKEN_OVERLAP_DEFAULT,
    DEFAULT_LOG_LEVEL,
    EXECUTION_PROVIDERS,
    FLARE_MODEL_DIR,
    FLARE_MODEL_REPO,
    FLARE_MODEL_REVISION,
    GIT_SHA_PATTERN,
    INFERENCE_BATCH_SIZE_DEFAULT,
    MAX_CONCURRENT_BATCHES_DEFAULT,
    MAX_INFLIGHT_REQUESTS_DEFAULT,
    MAX_TEXT_CHARS_DEFAULT,
    MODEL_KEYS,
    MODEL_MAX_SEQUENCE_LENGTH_DEFAULT,
    NEW_RELIC_LICENSE_KEY_MIN_LENGTH,
    SPARK_MODEL_DIR,
    SPARK_MODEL_REPO,
    SPARK_MODEL_REVISION,
)
from .interfaces import ConfigProvider
from .types import DeploymentEnvironment, ModelSettings


def deployment_flick() -> DeploymentEnvironment:
    """Fail closed: only an exact prod in ENV_TYPE is prod; never read from a file or AWS."""
    if os.environ.get("ENV_TYPE", "").strip().lower() == "prod":
        return DeploymentEnvironment.PROD
    return DeploymentEnvironment.DEV


def _positive_int_or_default(value: object, default: int) -> int:
    if isinstance(value, bool):
        return default
    if isinstance(value, int):
        return value if value > 0 else default
    if isinstance(value, str):
        try:
            parsed = int(value.strip())
        except ValueError:
            return default
        return parsed if parsed > 0 else default
    return default


def _non_negative_int_or_default(value: object, default: int) -> int:
    if isinstance(value, bool):
        return default
    if isinstance(value, int):
        return value if value >= 0 else default
    if isinstance(value, str):
        try:
            parsed = int(value.strip())
        except ValueError:
            return default
        return parsed if parsed >= 0 else default
    return default


def _unit_interval_or_default(value: object, default: float) -> float:
    if isinstance(value, bool):
        return default
    if isinstance(value, (int, float)):
        try:
            parsed = float(value)
        except OverflowError:  # an int too large to be a float is not a threshold
            return default
        return parsed if 0.0 <= parsed <= 1.0 else default
    if isinstance(value, str):
        try:
            parsed = float(value.strip())
        except ValueError:
            return default
        return parsed if 0.0 <= parsed <= 1.0 else default
    return default


class Settings(BaseModel):
    model_config = ConfigDict(validate_default=True)

    # Empty default + default validation: missing and bad keys share one
    # min_length failure path instead of "field required".
    api_key: str = Field(default="", min_length=API_KEY_MIN_LENGTH)

    # A public-repo pull needs no token; a blank seed is an unset one.
    hf_token: str | None = None

    # The gRPC server knob fails closed: unreadable or non-positive -> 50051.
    grpc_port: int = 50051

    # LOG_LEVEL gates every log sink; an unknown level fails the boot rather
    # than silently logging at the wrong verbosity.
    log_level: str = DEFAULT_LOG_LEVEL

    # The submission bound is admission, not truncation: a truncated document
    # changes the analysis, so over-limit text is rejected instead.
    max_text_chars: int = MAX_TEXT_CHARS_DEFAULT

    # The chunk window: the total sequence length per chunk, special tokens
    # included; the model ceiling clamps it down.
    chunk_token_limit: int = CHUNK_TOKEN_LIMIT_DEFAULT

    # The chunk overlap: tokens shared with the previous chunk, so a chunk's
    # model input carries context its scored region does not. 0 = no overlap.
    chunk_token_overlap: int = CHUNK_TOKEN_OVERLAP_DEFAULT

    # The batch width: the widest call the engine accepts, per model. The global
    # knob is the fallback; a per-model override wins over it.
    inference_batch_size: int = INFERENCE_BATCH_SIZE_DEFAULT
    flare_batch_size: int | None = None
    spark_batch_size: int | None = None

    # The engine pool's width per model: how many forward passes a model may
    # run at once. It is the model's admission too, so a saturated model sheds
    # the request instead of queueing work that would take minutes to drain.
    max_concurrent_batches: int = MAX_CONCURRENT_BATCHES_DEFAULT

    # The requests the server services at once, across every model.
    max_inflight_requests: int = MAX_INFLIGHT_REQUESTS_DEFAULT

    # The models this process serves, in the canonical key order. It is what
    # makes one model per card - and a light dev boot - expressible: a
    # process that serves only spark pulls and loads only spark.
    enabled_models: tuple[str, ...] = ("spark",)

    # The sequence ceiling per model: the length the artifact's build was
    # trained at. The artifact's declared length is a cross-check on this
    # number, never its source - one of the two pinned artifacts declares none.
    flare_max_sequence_length: int = MODEL_MAX_SEQUENCE_LENGTH_DEFAULT
    spark_max_sequence_length: int = MODEL_MAX_SEQUENCE_LENGTH_DEFAULT

    # The verdict threshold: the AI probability at which a document reads as
    # AI. A probability in [0,1], compared against the raw aggregate.
    ai_detection_threshold: float = AI_DETECTION_THRESHOLD_DEFAULT

    # Where pulled artifacts land; a volume mount in a container keeps restarts cheap.
    model_cache_dir: str = "./models"

    # The pull contract per model: repo, the pinned artifact revision, and the
    # in-repo directory that holds the build (fp32 for flare, fp16 for spark).
    flare_model_repo: str = FLARE_MODEL_REPO
    flare_model_revision: str = FLARE_MODEL_REVISION
    flare_model_dir: str = FLARE_MODEL_DIR
    spark_model_repo: str = SPARK_MODEL_REPO
    spark_model_revision: str = SPARK_MODEL_REVISION
    spark_model_dir: str = SPARK_MODEL_DIR

    # The load contract: requested execution providers (order is preference)
    # and the per-session intra-op budget; 0 leaves ONNX Runtime's default.
    inference_providers: tuple[str, ...] = ("CPUExecutionProvider",)
    ort_intra_op_threads: int = 0

    # The endpoint is the gate — unset is a legitimate disabled boot, so these
    # fields must never trip a credential-style min_length in any plane.
    otel_exporter_otlp_endpoint: str | None = None
    new_relic_license_key: str | None = None
    otel_service_name: str = "inference"
    otel_service_version: str | None = None
    otel_trace_sample_ratio: float = 1.0

    @field_validator("grpc_port", mode="before")
    @classmethod
    def _fail_closed_port(cls, value: object) -> int:
        return _positive_int_or_default(
            value, default=cls.model_fields["grpc_port"].default
        )

    @field_validator("log_level", mode="before")
    @classmethod
    def _known_log_level(cls, value: object) -> str:
        if value is None:
            return DEFAULT_LOG_LEVEL
        if not isinstance(value, str):
            raise TypeError(
                "LOG_LEVEL must be one of debug, info, warn, error, critical"
            )
        normalized = value.strip().lower()
        if not normalized:
            return DEFAULT_LOG_LEVEL
        if normalized == "warn":
            normalized = "warning"
        if normalized not in ("debug", "info", "warning", "error", "critical"):
            raise ValueError(
                "LOG_LEVEL must be one of debug, info, warn, error, critical; "
                f"got {value!r}"
            )
        return normalized

    @field_validator("max_text_chars", mode="before")
    @classmethod
    def _fail_closed_text_limit(cls, value: object) -> int:
        return _positive_int_or_default(
            value, default=cls.model_fields["max_text_chars"].default
        )

    @field_validator("chunk_token_limit", mode="before")
    @classmethod
    def _fail_closed_chunk_limit(cls, value: object) -> int:
        return _positive_int_or_default(
            value, default=cls.model_fields["chunk_token_limit"].default
        )

    @field_validator("chunk_token_overlap", mode="before")
    @classmethod
    def _fail_closed_chunk_overlap(cls, value: object) -> int:
        return _non_negative_int_or_default(
            value, default=cls.model_fields["chunk_token_overlap"].default
        )

    @field_validator("inference_batch_size", mode="before")
    @classmethod
    def _fail_closed_batch_size(cls, value: object) -> int:
        return _positive_int_or_default(
            value, default=cls.model_fields["inference_batch_size"].default
        )

    @field_validator("flare_batch_size", "spark_batch_size", mode="before")
    @classmethod
    def _fail_closed_model_batch_size(cls, value: object) -> int | None:
        """An unusable override is no override: the global knob governs."""
        if value is None:
            return None
        return _positive_int_or_default(value, default=0) or None

    @field_validator(
        "flare_max_sequence_length", "spark_max_sequence_length", mode="before"
    )
    @classmethod
    def _fail_closed_model_sequence_length(cls, value: object) -> int:
        return _positive_int_or_default(
            value, default=MODEL_MAX_SEQUENCE_LENGTH_DEFAULT
        )

    @field_validator("enabled_models", mode="before")
    @classmethod
    def _fail_closed_enabled_models(cls, value: object) -> tuple[str, ...]:
        """The served set: known names only, at least one, in the canonical order."""
        if isinstance(value, str):
            items: list[object] = list(value.split(","))
        elif isinstance(value, (list, tuple)):
            items = list(value)
        else:
            raise TypeError(
                "enabled_models must be a CSV string or a sequence of names"
            )
        names: list[str] = []
        for item in items:
            if not isinstance(item, str):
                raise TypeError("every enabled model must be a name string")
            name = item.strip()
            if name and name not in names:
                names.append(name)
        if not names:
            raise ValueError("at least one model must be enabled")
        unknown = [name for name in names if name not in MODEL_KEYS]
        if unknown:
            raise ValueError(
                f"unknown model(s): {', '.join(unknown)}; "
                f"known: {', '.join(MODEL_KEYS)}"
            )
        return tuple(name for name in MODEL_KEYS if name in names)

    @field_validator("max_concurrent_batches", "max_inflight_requests", mode="before")
    @classmethod
    def _fail_closed_concurrency_knobs(cls, value: object, info: ValidationInfo) -> int:
        field_name = cast(str, info.field_name)
        return _positive_int_or_default(
            value, default=cls.model_fields[field_name].default
        )

    @field_validator("ai_detection_threshold", mode="before")
    @classmethod
    def _fail_closed_detection_threshold(cls, value: object) -> float:
        """A threshold outside the unit interval is meaningless: the default governs."""
        return _unit_interval_or_default(
            value, default=cls.model_fields["ai_detection_threshold"].default
        )

    @field_validator("hf_token", mode="before")
    @classmethod
    def _a_blank_token_is_an_unset_one(cls, value: object) -> object:
        if isinstance(value, str):
            return value.strip() or None
        return value

    @field_validator("flare_model_revision", "spark_model_revision")
    @classmethod
    def _revisions_are_full_pinned_shas(cls, value: str) -> str:
        if not GIT_SHA_PATTERN.fullmatch(value):
            raise ValueError(
                "model revisions must be full 40-character lowercase git SHAs"
            )
        return value

    @field_validator("inference_providers", mode="before")
    @classmethod
    def _fail_closed_providers(cls, value: object) -> tuple[str, ...]:
        if isinstance(value, str):
            items: list[object] = list(value.split(","))
        elif isinstance(value, (list, tuple)):
            items = list(value)
        else:
            raise TypeError(
                "inference_providers must be a CSV string or a sequence of names"
            )
        names: list[str] = []
        for item in items:
            if not isinstance(item, str):
                raise TypeError("every inference provider must be a name string")
            name = item.strip()
            if name and name not in names:
                names.append(name)
        if not names:
            raise ValueError("at least one inference provider is required")
        unknown = [name for name in names if name not in EXECUTION_PROVIDERS]
        if unknown:
            raise ValueError(
                f"unknown inference provider(s): {', '.join(unknown)}; "
                f"known: {', '.join(sorted(EXECUTION_PROVIDERS))}"
            )
        return tuple(names)

    @field_validator("ort_intra_op_threads", mode="before")
    @classmethod
    def _fail_closed_threads(cls, value: object) -> int:
        return _positive_int_or_default(value, default=0)

    @model_validator(mode="after")
    def _gate_chunk_overlap(self) -> "Settings":
        """The cheap pre-check: an overlap the limit alone forbids fails the boot
        before the models are pulled. The binding rule - the overlap against the
        window the model's own ceiling leaves - belongs to the preparation
        plane, which is the only one that knows the tokenizer's special tokens.
        """
        if self.chunk_token_overlap >= self.chunk_token_limit:
            raise ValueError(
                f"chunk_token_overlap={self.chunk_token_overlap} is not usable: the chunk "
                f"window is at most CHUNK_TOKEN_LIMIT={self.chunk_token_limit} tokens, so "
                "the overlap must be less than it"
            )
        return self

    @model_validator(mode="after")
    def _gate_observability(self) -> "Settings":
        """A blank endpoint is an unset one: normalized here, so this field alone is the gate."""
        endpoint = (self.otel_exporter_otlp_endpoint or "").strip()
        if not endpoint:
            self.otel_exporter_otlp_endpoint = None
            return self
        self.otel_exporter_otlp_endpoint = endpoint
        key = self.new_relic_license_key
        if key is None or len(key) < NEW_RELIC_LICENSE_KEY_MIN_LENGTH:
            raise ValueError(
                "OTEL_EXPORTER_OTLP_ENDPOINT is set, so NEW_RELIC_LICENSE_KEY must "
                f"be at least {NEW_RELIC_LICENSE_KEY_MIN_LENGTH} characters "
                "(the ingest license key, the Orbit declaration's floor)"
            )
        return self

    @field_validator("otel_trace_sample_ratio")
    @classmethod
    def _sample_stays_inside_its_unit_interval(cls, value: float) -> float:
        if not 0.0 < value <= 1.0:
            raise ValueError(
                "otel_trace_sample_ratio must lie in the interval (0, 1] (observability.md)"
            )
        return value

    @classmethod
    def from_provider(cls, provider: ConfigProvider) -> "Settings":
        """Consume-first: a seeded key without a matching field is ignored."""
        values: dict[str, str] = {}
        for name in cls.model_fields:
            value = provider.get(name.upper())
            if value is not None:
                values[name] = value
        # model_validate, not __init__: string-typed plane values must enter
        # through validation, where the before-validators own the coercion.
        return cls.model_validate(values)

    def model_settings(self, model_key: str) -> ModelSettings:
        """One model's knobs: the per-model fields behind a single accessor."""
        if model_key not in MODEL_KEYS:
            raise KeyError(f"unknown model key: {model_key}")
        return ModelSettings(
            key=model_key,
            repo=getattr(self, f"{model_key}_model_repo"),
            revision=getattr(self, f"{model_key}_model_revision"),
            artifact_dir=getattr(self, f"{model_key}_model_dir"),
            max_sequence_length=getattr(self, f"{model_key}_max_sequence_length"),
            batch_size=getattr(self, f"{model_key}_batch_size"),
        )

    def model_settings_all(self) -> tuple[ModelSettings, ...]:
        """Every model's knobs, in the canonical key order."""
        return tuple(self.model_settings(key) for key in MODEL_KEYS)

    def max_sequence_lengths(self) -> dict[str, int]:
        """Each model's sequence ceiling, keyed by model key."""
        return {
            model.key: model.max_sequence_length for model in self.model_settings_all()
        }

    def batch_size_for(self, model_key: str) -> int:
        """The widest call one model accepts: its own override, else the global knob."""
        if model_key not in MODEL_KEYS:
            return self.inference_batch_size
        override = self.model_settings(model_key).batch_size
        return override if override is not None else self.inference_batch_size
