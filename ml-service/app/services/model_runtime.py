from __future__ import annotations

import json
import math
import os
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from app.model_registry.registry import ModelMetadata
from app.services.feature_engineering import build_features, observed_feature_count
from app.services.predictor_core import build_stub_prediction
from app.services.tabular_ridge import TabularRidgeArtifact

try:
    from catboost import CatBoostRegressor  # type: ignore
except Exception:  # pragma: no cover - optional dependency
    CatBoostRegressor = None


@dataclass
class RuntimeResult:
    prediction: dict[str, Any]
    loaded_backend: str
    diagnostics: dict[str, Any] = field(default_factory=dict)


class ModelRuntime:
    def predict(
        self,
        valuation_type: str,
        property_data: dict[str, Any],
        metadata: ModelMetadata,
    ) -> RuntimeResult:
        raise NotImplementedError


class StubRuntime(ModelRuntime):
    def predict(
        self,
        valuation_type: str,
        property_data: dict[str, Any],
        metadata: ModelMetadata,
    ) -> RuntimeResult:
        return RuntimeResult(
            prediction=build_stub_prediction(
                valuation_type=valuation_type,
                property_data=property_data,
                model_name=metadata.model_name,
                model_version=metadata.model_version,
                feature_schema_version=metadata.feature_schema_version,
            ),
            loaded_backend="stub",
        )


class TabularRidgeRuntime(ModelRuntime):
    def __init__(self, artifact_path: Path) -> None:
        self._artifact = TabularRidgeArtifact(artifact_path)

    def predict(
        self,
        valuation_type: str,
        property_data: dict[str, Any],
        metadata: ModelMetadata,
    ) -> RuntimeResult:
        return RuntimeResult(
            prediction=self._artifact.predict(valuation_type, property_data),
            loaded_backend="tabular_ridge",
            diagnostics={"data_period": self._artifact.payload.get("data_period", {})},
        )


class LinearArtifactRuntime(ModelRuntime):
    """Compatibility runtime for the old hand-written linear JSON artifacts."""

    def __init__(self, artifact_path: Path) -> None:
        payload = json.loads(artifact_path.read_text(encoding="utf-8"))
        self._intercept = float(payload["intercept"])
        self._weights = {str(key): float(value) for key, value in payload["weights"].items()}
        self._residual_std = max(float(payload.get("residual_std", 0.06)), 0.03)

    def predict(
        self,
        valuation_type: str,
        property_data: dict[str, Any],
        metadata: ModelMetadata,
    ) -> RuntimeResult:
        features = build_features(valuation_type, property_data)
        p50 = self._intercept
        contributions: list[tuple[str, float]] = []
        for feature_name, feature_value in features.items():
            weight = self._weights.get(feature_name, 0.0)
            contribution = weight * feature_value
            contributions.append((feature_name, contribution))
            p50 += contribution

        p50 = max(p50, 1_000_000.0)
        p10 = p50 * (1.0 - self._residual_std)
        p90 = p50 * (1.0 + self._residual_std)
        confidence_score = min(0.58 + observed_feature_count(property_data) * 0.05, 0.93)

        factors = []
        for feature_name, contribution in sorted(contributions, key=lambda item: abs(item[1]), reverse=True)[:3]:
            if math.isclose(contribution, 0.0, abs_tol=1e-9):
                continue
            factors.append(
                {
                    "name": feature_name,
                    "direction": "positive" if contribution > 0 else "negative",
                    "strength": round(min(abs(contribution) / max(p50, 1.0), 1.0), 2),
                    "description": describe_factor(feature_name),
                }
            )
        if not factors:
            factors.append(
                {
                    "name": "baseline",
                    "direction": "neutral",
                    "strength": 0.0,
                    "description": "Artifact model relied on baseline coefficients because few features were present.",
                }
            )

        return RuntimeResult(
            prediction={
                "model_name": metadata.model_name,
                "model_version": metadata.model_version,
                "feature_schema_version": metadata.feature_schema_version,
                "p10": round(p10, 2),
                "p50": round(p50, 2),
                "p90": round(p90, 2),
                "confidence_score": round(confidence_score, 2),
                "factors": factors,
                "summary": "Legacy linear artifact returned a deterministic valuation interval.",
            },
            loaded_backend="linear_artifact",
        )


class CatBoostArtifactRuntime(ModelRuntime):
    def __init__(self, artifact_path: Path) -> None:
        if CatBoostRegressor is None:
            raise RuntimeError("catboost package is not installed")
        self._model = CatBoostRegressor()
        self._model.load_model(str(artifact_path))

    def predict(
        self,
        valuation_type: str,
        property_data: dict[str, Any],
        metadata: ModelMetadata,
    ) -> RuntimeResult:
        features = build_features(valuation_type, property_data)
        feature_vector = [[
            features["bias_area_total"],
            features["rooms"],
            features["floor"],
            features["floors_total"],
            features["district_score"],
            features["condition_score"],
            features["commercial_subtype_score"],
            features["is_commercial"],
            features["is_first_floor_commercial"],
        ]]
        p50 = float(self._model.predict(feature_vector)[0])
        interval_ratio = float(os.getenv("ML_PREDICTION_INTERVAL_RATIO", "0.08"))
        p10 = p50 * (1.0 - interval_ratio)
        p90 = p50 * (1.0 + interval_ratio)
        confidence_score = min(0.62 + observed_feature_count(property_data) * 0.05, 0.95)

        return RuntimeResult(
            prediction={
                "model_name": metadata.model_name,
                "model_version": metadata.model_version,
                "feature_schema_version": metadata.feature_schema_version,
                "p10": round(p10, 2),
                "p50": round(p50, 2),
                "p90": round(p90, 2),
                "confidence_score": round(confidence_score, 2),
                "factors": [
                    {
                        "name": "artifact_model",
                        "direction": "positive",
                        "strength": 0.5,
                        "description": "CatBoost artifact was loaded and used for inference.",
                    }
                ],
                "summary": "CatBoost artifact returned a point estimate expanded into a valuation interval.",
            },
            loaded_backend="catboost",
        )


def build_runtime(metadata: ModelMetadata) -> ModelRuntime:
    backend = os.getenv("ML_MODEL_BACKEND", "artifact").strip().lower()
    if backend == "stub":
        return StubRuntime()

    artifact_path = Path(metadata.artifact_path) if metadata.artifact_path else None
    if artifact_path and artifact_path.exists():
        if artifact_path.suffix == ".cbm":
            try:
                return CatBoostArtifactRuntime(artifact_path)
            except Exception:
                if backend == "catboost":
                    raise
        if artifact_path.suffix == ".json":
            try:
                return TabularRidgeRuntime(artifact_path)
            except Exception:
                return LinearArtifactRuntime(artifact_path)

    return StubRuntime()


def describe_factor(feature_name: str) -> str:
    descriptions = {
        "bias_area_total": "Total area is the strongest driver of the estimated market value.",
        "rooms": "Room count shifts the residential segment baseline.",
        "floor": "Floor level adjusts accessibility and view premium.",
        "floors_total": "Building height influences liquidity and segment profile.",
        "district_score": "District coefficient captures location premium or discount.",
        "condition_score": "Property condition changes expected market value.",
        "commercial_subtype_score": "Commercial subtype affects street and tenant demand.",
        "is_first_floor_commercial": "Street-level commercial units usually trade at a premium.",
    }
    return descriptions.get(feature_name, "Feature contribution from the trained artifact model.")
