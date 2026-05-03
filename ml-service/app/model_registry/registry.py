from __future__ import annotations

import os
from dataclasses import dataclass
from pathlib import Path


ML_SERVICE_DIR = Path(__file__).resolve().parents[2]


@dataclass(frozen=True)
class ModelMetadata:
    model_name: str
    model_version: str
    feature_schema_version: str
    artifact_path: str | None = None


class ModelRegistry:
    def get_active_metadata(self, valuation_type: str) -> ModelMetadata:
        model_version = os.getenv("ML_MODEL_VERSION", "2026-05-03")
        feature_schema_version = os.getenv("ML_FEATURE_SCHEMA_VERSION", "v2")
        artifact_path = self._resolve_artifact_path(valuation_type)

        if artifact_path and artifact_path.name.startswith("tabular_ridge"):
            model_name = f"tabular_ridge_{valuation_type}_v1"
        elif artifact_path and artifact_path.suffix == ".cbm":
            model_name = f"catboost_{valuation_type}_v1"
        elif artifact_path:
            model_name = f"legacy_linear_{valuation_type}_v1"
            feature_schema_version = "v1"
        else:
            model_name = f"stub_{valuation_type}_v1"

        return ModelMetadata(
            model_name=model_name,
            model_version=model_version,
            feature_schema_version=feature_schema_version,
            artifact_path=str(artifact_path) if artifact_path else None,
        )

    def _resolve_artifact_path(self, valuation_type: str) -> Path | None:
        env_specific = os.getenv(f"ML_ARTIFACT_{valuation_type.upper()}_PATH")
        env_common = os.getenv("ML_ARTIFACT_PATH")
        candidates = [env_specific, env_common]
        candidates.extend(
            str(path)
            for path in (
                ML_SERVICE_DIR / "artifacts" / f"tabular_ridge_{valuation_type}_v1.json",
                ML_SERVICE_DIR / "artifacts" / f"catboost_{valuation_type}_v1.cbm",
                ML_SERVICE_DIR / "artifacts" / f"linear_{valuation_type}_v1.json",
            )
        )
        for raw_path in candidates:
            if not raw_path:
                continue
            path = Path(raw_path)
            if path.exists():
                return path
        return None
