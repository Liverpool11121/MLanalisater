from __future__ import annotations

import os
from dataclasses import dataclass


@dataclass(frozen=True)
class ModelMetadata:
    model_name: str
    model_version: str
    feature_schema_version: str


class ModelRegistry:
    def get_active_metadata(self, valuation_type: str) -> ModelMetadata:
        model_version = os.getenv("ML_MODEL_VERSION", "2026-03-27")
        feature_schema_version = os.getenv("ML_FEATURE_SCHEMA_VERSION", "v1")
        model_name = f"comparables_{valuation_type}_v1"
        return ModelMetadata(
            model_name=model_name,
            model_version=model_version,
            feature_schema_version=feature_schema_version,
        )
