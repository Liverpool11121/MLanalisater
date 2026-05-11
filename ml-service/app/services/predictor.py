from __future__ import annotations

from app.model_registry.registry import ModelRegistry
from app.schemas.predict import PredictRequest, PredictResponse
from app.services.comparables_engine import predict_from_candidates
from app.services.model_runtime import ModelRuntime, build_runtime


class PredictorService:
    def __init__(self) -> None:
        self._registry = ModelRegistry()
        self._runtimes: dict[str, ModelRuntime] = {}

    def predict(self, payload: PredictRequest, request_id: str | None = None) -> PredictResponse:
        metadata = self._registry.get_active_metadata(payload.valuation_type, payload.model_id)
        property_payload = payload.property.dict()
        if request_id and not payload.context.request_id:
            payload.context.request_id = request_id

        if metadata.runtime != "comparables":
            runtime = self._runtimes.get(metadata.model_id)
            if runtime is None:
                runtime = build_runtime(metadata)
                self._runtimes[metadata.model_id] = runtime
            result = runtime.predict(payload.valuation_type, property_payload, metadata).prediction
            return PredictResponse(**result)

        response = predict_from_candidates(
            valuation_type=payload.valuation_type,
            property_data=property_payload,
            candidate_pool=[item.dict() for item in payload.candidate_pool],
            model_id=metadata.model_id,
            model_name=metadata.model_name,
            model_version=metadata.model_version,
            feature_schema_version=metadata.feature_schema_version,
        )
        return PredictResponse(**response)

    def list_models(self):
        return self._registry.list_models()
