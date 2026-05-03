from __future__ import annotations

from datetime import date
from typing import Any

from app.model_registry.registry import ModelRegistry
from app.schemas.predict import PredictRequest, PredictResponse
from app.services.comparables_engine import predict_from_candidates
from app.services.model_runtime import RuntimeResult, build_runtime


class PredictorService:
    def __init__(self) -> None:
        self._registry = ModelRegistry()

    def predict(self, payload: PredictRequest, request_id: str | None = None) -> PredictResponse:
        metadata = self._registry.get_active_metadata(payload.valuation_type)
        property_payload = dump_model(payload.property)
        if request_id and not payload.context.request_id:
            payload.context.request_id = request_id

        model_runtime = build_runtime(metadata)
        model_result = model_runtime.predict(payload.valuation_type, property_payload, metadata)
        candidate_pool = [dump_model(item) for item in payload.candidate_pool]

        try:
            comparables_response = predict_from_candidates(
                valuation_type=payload.valuation_type,
                property_data=property_payload,
                candidate_pool=candidate_pool,
                model_name=metadata.model_name,
                model_version=metadata.model_version,
                feature_schema_version=metadata.feature_schema_version,
            )
        except ValueError as error:
            response = model_only_response(model_result, str(error))
        else:
            response = blend_with_comparables(model_result, comparables_response)
        return PredictResponse(**response)


def dump_model(model: Any) -> dict[str, Any]:
    if hasattr(model, "model_dump"):
        return model.model_dump()
    return model.dict()


def model_only_response(model_result: RuntimeResult, reason: str) -> dict[str, Any]:
    prediction = model_result.prediction
    return {
        "valuation_method": f"{model_result.loaded_backend}_model_v1",
        "model_name": prediction["model_name"],
        "model_version": prediction["model_version"],
        "feature_schema_version": prediction["feature_schema_version"],
        "p10": prediction["p10"],
        "p50": prediction["p50"],
        "p90": prediction["p90"],
        "confidence_score": prediction["confidence_score"],
        "factors": prediction["factors"],
        "summary": prediction["summary"] + f" Аналоги не использованы: {reason}.",
        "comparables": [],
        "data_source_summary": "Модельный fallback без достаточного candidate_pool.",
    }


def blend_with_comparables(model_result: RuntimeResult, comparables_response: dict[str, Any]) -> dict[str, Any]:
    prediction = model_result.prediction
    model_weight = model_weight_for(model_result, comparables_response)
    comparables_weight = 1.0 - model_weight

    def blended(field: str) -> float:
        return round(
            comparables_weight * float(comparables_response[field]) + model_weight * float(prediction[field]),
            2,
        )

    p10 = blended("p10")
    p50 = blended("p50")
    p90 = blended("p90")
    if p10 > p50:
        p10 = min(float(comparables_response["p10"]), float(prediction["p10"]), p50)
    if p90 < p50:
        p90 = max(float(comparables_response["p90"]), float(prediction["p90"]), p50)

    confidence_score = round(
        min(
            0.95,
            comparables_weight * float(comparables_response["confidence_score"])
            + model_weight * float(prediction["confidence_score"])
            + (0.03 if model_weight else 0.0),
        ),
        2,
    )
    valuation_method = (
        "hybrid_tabular_model_plus_comparables_v1"
        if model_weight
        else comparables_response["valuation_method"]
    )

    factors = list(comparables_response.get("factors") or [])
    if model_weight:
        factors.extend(list(prediction.get("factors") or [])[:2])
    factors = dedupe_factors(factors)[:5]

    if model_weight:
        summary = (
            f"Гибридная оценка: {int(comparables_weight * 100)}% веса у выбранных аналогов и "
            f"{int(model_weight * 100)}% у табличной модели. Итоговый ориентир: {round(p50):.0f} ₽."
        )
        data_source_summary = (
            f"{comparables_response['data_source_summary']}. "
            f"Модельный backend: {model_result.loaded_backend}."
        )
    else:
        summary = comparables_response["summary"]
        data_source_summary = comparables_response["data_source_summary"]

    return {
        "valuation_method": valuation_method,
        "model_name": prediction["model_name"],
        "model_version": prediction["model_version"],
        "feature_schema_version": prediction["feature_schema_version"],
        "p10": round(p10, 2),
        "p50": round(p50, 2),
        "p90": round(p90, 2),
        "confidence_score": confidence_score,
        "factors": factors,
        "summary": summary,
        "comparables": comparables_response["comparables"],
        "data_source_summary": data_source_summary,
    }


def model_weight_for(model_result: RuntimeResult, comparables_response: dict[str, Any]) -> float:
    if model_result.loaded_backend == "stub":
        return 0.0

    # Аналоги являются более свежим рыночным сигналом. Если обучающий датасет
    # существенно старше текущих аналогов, модель оставляем только слабым prior.
    period_end = (model_result.diagnostics.get("data_period") or {}).get("end")
    latest_comp_date = latest_observed_at(comparables_response.get("comparables") or [])
    if period_end and latest_comp_date:
        period = parse_date(period_end)
        observed = parse_date(latest_comp_date)
        if period and observed and (observed - period).days > 180:
            return 0.15
    return 0.35


def latest_observed_at(comparables: list[dict[str, Any]]) -> str | None:
    dates = [str(item.get("observed_at"))[:10] for item in comparables if item.get("observed_at")]
    return max(dates) if dates else None


def parse_date(value: str) -> date | None:
    try:
        return date.fromisoformat(value[:10])
    except (TypeError, ValueError):
        return None


def dedupe_factors(factors: list[dict[str, Any]]) -> list[dict[str, Any]]:
    result: list[dict[str, Any]] = []
    seen: set[str] = set()
    for factor in factors:
        name = str(factor.get("name") or "")
        if not name or name in seen:
            continue
        seen.add(name)
        result.append(factor)
    return result
