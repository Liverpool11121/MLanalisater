from __future__ import annotations

from app.model_registry.registry import ModelRegistry
from app.schemas.predict import PredictRequest, PredictResponse
from app.services.comparables_engine import predict_from_candidates


class PredictorService:
    def __init__(self) -> None:
        self._registry = ModelRegistry()

    def predict(self, payload: PredictRequest, request_id: str | None = None) -> PredictResponse:
        metadata = self._registry.get_active_metadata(payload.valuation_type)
        property_payload = payload.property.dict()
        if request_id and not payload.context.request_id:
            payload.context.request_id = request_id

        response = predict_from_candidates(
            valuation_type=payload.valuation_type,
            property_data=property_payload,
            candidate_pool=[item.dict() for item in payload.candidate_pool],
            model_name=metadata.model_name,
            model_version=metadata.model_version,
            feature_schema_version=metadata.feature_schema_version,
        )
        return PredictResponse(**response)
