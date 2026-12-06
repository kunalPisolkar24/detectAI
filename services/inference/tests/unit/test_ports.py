"""The ports the slices depend on: their shape is part of the architecture,
so a drift in one side of a seam fails here instead of at boot.
"""

from typing import cast

from app.config import ConfigProvider, DevConfig, ProdConfig
from app.inference.preprocessing import FastTokenizer, Tokenizer
from app.models import ArtifactStore, LoadedModel, ModelLoader, OnnxModelLoader
from app.models.pulling import HuggingFaceStore
from app.observability import NullObservability, Observability, ObservabilityService


def _attrs(protocol: type) -> frozenset[str]:
    return cast(frozenset[str], protocol.__protocol_attrs__)


def test_the_config_provider_is_one_method_wide() -> None:
    assert ConfigProvider.__abstractmethods__ == frozenset({"get"})
    assert callable(DevConfig.get)
    assert callable(ProdConfig.get)


def test_the_tokenizer_port_carries_ids_and_offsets() -> None:
    assert _attrs(Tokenizer) == {
        "cls_token_id",
        "sep_token_id",
        "pad_token_id",
        "special_token_count",
        "encode",
    }
    assert callable(FastTokenizer.encode)


def test_the_artifact_store_port_locates_then_pulls() -> None:
    assert _attrs(ArtifactStore) == {"locate", "pull"}
    assert callable(HuggingFaceStore.locate)
    assert callable(HuggingFaceStore.pull)


def test_the_load_port_returns_named_models() -> None:
    assert _attrs(ModelLoader) == {"load_all"}
    assert callable(OnnxModelLoader.load_all)
    assert set(LoadedModel.__dataclass_fields__) == {
        "key",
        "session",
        "tokenizer",
        "max_sequence_length",
        "providers",
    }


def test_the_observability_port_is_the_exception_safe_seam() -> None:
    assert _attrs(Observability) == {
        "annotate_model",
        "mark_failed",
        "track_document",
        "track_batch",
        "record_engine_duration",
        "shutdown",
    }
    for realization in (NullObservability, ObservabilityService):
        for method in _attrs(Observability):
            assert callable(getattr(realization, method))
