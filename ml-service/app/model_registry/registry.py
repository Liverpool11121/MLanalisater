from __future__ import annotations

import json
import os
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any


ARTIFACT_DIR = Path(__file__).resolve().parents[2] / "artifacts"
MANIFEST_PATH = ARTIFACT_DIR / "model_manifest.json"
DEFAULT_MODEL_ID = "comparables_v1"


@dataclass(frozen=True)
class ModelMetadata:
    model_id: str
    display_name: str
    valuation_types: tuple[str, ...]
    model_name: str
    model_version: str
    feature_schema_version: str
    runtime: str
    valuation_method: str
    artifact_path: str | None = None
    description: str = ""
    metrics: dict[str, Any] = field(default_factory=dict)
    is_default: bool = False


class ModelRegistry:
    def __init__(self, manifest_path: Path | None = None) -> None:
        self._manifest_path = manifest_path or MANIFEST_PATH
        self._models = self._load_models()

    def get_active_metadata(self, valuation_type: str, model_id: str | None = None) -> ModelMetadata:
        requested = (model_id or os.getenv("ML_DEFAULT_MODEL_ID", DEFAULT_MODEL_ID)).strip() or DEFAULT_MODEL_ID
        for model in self._models:
            if model.model_id == requested and valuation_type in model.valuation_types:
                return model

        if requested != DEFAULT_MODEL_ID:
            for model in self._models:
                if model.model_id == DEFAULT_MODEL_ID and valuation_type in model.valuation_types:
                    return model

        raise ValueError(f"model_id {requested!r} does not support valuation_type {valuation_type!r}")

    def list_models(self) -> list[ModelMetadata]:
        return list(self._models)

    def _load_models(self) -> list[ModelMetadata]:
        models = default_models()
        if not self._manifest_path.exists():
            return models

        payload = json.loads(self._manifest_path.read_text(encoding="utf-8"))
        for raw in payload.get("models", []):
            model = metadata_from_dict(raw)
            models = [item for item in models if item.model_id != model.model_id]
            models.append(model)
        return sorted(models, key=lambda item: (not item.is_default, item.display_name))


def default_models() -> list[ModelMetadata]:
    model_version = os.getenv("ML_MODEL_VERSION", "2026-03-27")
    feature_schema_version = os.getenv("ML_FEATURE_SCHEMA_VERSION", "v1")
    return [
        ModelMetadata(
            model_id=DEFAULT_MODEL_ID,
            display_name="Comparables Engine v1",
            valuation_types=("residential", "commercial"),
            model_name="comparables_engine_v1",
            model_version=model_version,
            feature_schema_version=feature_schema_version,
            runtime="comparables",
            valuation_method="comparables_engine_v1",
            description="Local comparable-listings engine with adjusted weighted median.",
            metrics={"source": "seed_market_listings"},
            is_default=True,
        )
    ]


def metadata_from_dict(raw: dict[str, Any]) -> ModelMetadata:
    artifact_path = raw.get("artifact_path")
    if artifact_path:
        path = Path(str(artifact_path))
        if not path.is_absolute():
            artifact_path = str((ARTIFACT_DIR / path).resolve())

    return ModelMetadata(
        model_id=str(raw["id"]),
        display_name=str(raw.get("display_name") or raw["id"]),
        valuation_types=tuple(str(value) for value in raw.get("valuation_types", ["residential", "commercial"])),
        model_name=str(raw.get("model_name") or raw["id"]),
        model_version=str(raw.get("model_version") or "unknown"),
        feature_schema_version=str(raw.get("feature_schema_version") or "tx_v1"),
        runtime=str(raw.get("runtime") or "sklearn_artifact"),
        valuation_method=str(raw.get("valuation_method") or "transaction_model_v1"),
        artifact_path=artifact_path,
        description=str(raw.get("description") or ""),
        metrics=dict(raw.get("metrics") or {}),
        is_default=bool(raw.get("is_default", False)),
    )
