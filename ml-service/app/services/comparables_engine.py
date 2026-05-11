from __future__ import annotations
import os

from collections import Counter
from statistics import median
from typing import Any


def predict_from_candidates(
    valuation_type: str,
    property_data: dict[str, Any],
    candidate_pool: list[dict[str, Any]],
    model_id: str,
    model_name: str,
    model_version: str,
    feature_schema_version: str,
) -> dict[str, Any]:
    filtered = [
        candidate
        for candidate in candidate_pool
        if candidate.get("listing_price") not in (None, "")
        and candidate.get("area_total") not in (None, "", 0)
        and same_segment(valuation_type, property_data, candidate)
    ]
    if not filtered:
        raise ValueError("candidate_pool must contain at least one comparable")

    scored: list[dict[str, Any]] = []
    for candidate in filtered:
        similarity = similarity_score(valuation_type, property_data, candidate)
        scored.append(
            {
                "raw": candidate,
                "similarity_score": similarity,
                "adjusted_price": adjusted_price_total(valuation_type, property_data, candidate),
                "match_reason": match_reason(valuation_type, property_data, candidate),
            }
        )

    scored.sort(key=lambda item: item["similarity_score"], reverse=True)
    selected = scored[:7]
    if len(selected) < 3:
        raise ValueError("candidate_pool is too small for stable valuation")

    adjusted_prices = [float(item["adjusted_price"]) for item in selected]
    weights = [float(item["similarity_score"]) for item in selected]

    p50 = weighted_median(adjusted_prices, weights)
    p10 = empirical_quantile(adjusted_prices, 0.10)
    p90 = empirical_quantile(adjusted_prices, 0.90)
    if p10 > p50:
        p10 = min(adjusted_prices)
    if p90 < p50:
        p90 = max(adjusted_prices)

    # Market adjustment factor (env-configurable, e.g. 1.12 = +12%)
    adjustment = float(os.getenv("MARKET_ADJUSTMENT_FACTOR", "1.0"))

    comparables = [
        {
            "listing_id": item["raw"]["listing_id"],
            "source_name": item["raw"]["source_name"],
            "source_url": item["raw"].get("source_url"),
            "district": item["raw"].get("district"),
            "area_total": item["raw"].get("area_total"),
            "rooms": item["raw"].get("rooms"),
            "floor": item["raw"].get("floor"),
            "condition": item["raw"].get("condition"),
            "listing_price": item["raw"].get("listing_price"),
            "adjusted_price": round(float(item["adjusted_price"]), 2),
            "similarity_score": round(float(item["similarity_score"]), 4),
            "match_reason": item["match_reason"],
        }
        for item in selected[:5]
    ]

    data_source_summary = build_data_source_summary(selected)
    return {
        "valuation_method": "comparables_engine_v1",
        "model_id": model_id,
        "model_name": model_name,
        "model_version": model_version,
        "feature_schema_version": feature_schema_version,
        "p10": round(p10 * adjustment, 2),
        "p50": round(p50 * adjustment, 2),
        "p90": round(p90 * adjustment, 2),
        "confidence_score": round(build_confidence_score(selected, adjusted_prices), 2),
        "factors": build_factors(valuation_type, property_data, selected),
        "summary": (
            f"Оценка рассчитана по {len(selected)} сопоставимым объявлениям из локальной рыночной базы. "
            f"Медианный ориентир составляет {round(p50 * adjustment):.0f} ₽, интервал отражает разброс выбранных аналогов."
        ),
        "comparables": comparables,
        "data_source_summary": data_source_summary,
    }


def same_segment(valuation_type: str, subject: dict[str, Any], candidate: dict[str, Any]) -> bool:
    if candidate.get("valuation_type") != valuation_type:
        return False

    if valuation_type == "residential":
        subject_type = subject.get("property_type")
        candidate_type = candidate.get("property_type")
        if subject_type and candidate_type and subject_type != candidate_type:
            return False
    else:
        subject_subtype = subject.get("commercial_subtype")
        candidate_subtype = candidate.get("commercial_subtype")
        if subject_subtype and candidate_subtype and subject_subtype != candidate_subtype:
            return False

    return True


def similarity_score(valuation_type: str, subject: dict[str, Any], candidate: dict[str, Any]) -> float:
    penalty = 0.0

    subject_area = float(subject.get("area_total") or 0.0)
    candidate_area = float(candidate.get("area_total") or 0.0)
    if subject_area and candidate_area:
        penalty += min(abs(subject_area - candidate_area) / max(subject_area, 1.0), 1.0) * 0.45

    if subject.get("district") and candidate.get("district") and subject["district"] != candidate["district"]:
        penalty += 0.18

    subject_floor = int(subject.get("floor") or 0)
    candidate_floor = int(candidate.get("floor") or 0)
    if subject_floor and candidate_floor:
        penalty += min(abs(subject_floor - candidate_floor) * 0.03, 0.18)

    if subject.get("condition") and candidate.get("condition") and subject["condition"] != candidate["condition"]:
        penalty += 0.08

    if valuation_type == "residential":
        penalty += residential_penalty(subject, candidate)
    else:
        penalty += commercial_penalty(subject, candidate)

    return max(0.05, 1.0 - penalty)


def residential_penalty(subject: dict[str, Any], candidate: dict[str, Any]) -> float:
    penalty = 0.0
    subject_rooms = int(subject.get("rooms") or 0)
    candidate_rooms = int(candidate.get("rooms") or 0)
    penalty += min(abs(subject_rooms - candidate_rooms) * 0.12, 0.36)

    subject_type = subject.get("property_type")
    candidate_type = candidate.get("property_type")
    if subject_type and candidate_type and subject_type != candidate_type:
        penalty += 0.12
    return penalty


def commercial_penalty(subject: dict[str, Any], candidate: dict[str, Any]) -> float:
    penalty = 0.0
    subject_subtype = subject.get("commercial_subtype")
    candidate_subtype = candidate.get("commercial_subtype")
    if subject_subtype and candidate_subtype and subject_subtype != candidate_subtype:
        penalty += 0.16
    return penalty


def adjusted_price_total(valuation_type: str, subject: dict[str, Any], candidate: dict[str, Any]) -> float:
    candidate_price = float(candidate.get("listing_price") or 0.0)
    candidate_area = float(candidate.get("area_total") or 1.0)
    subject_area = float(subject.get("area_total") or candidate_area)

    adjusted = candidate_price / max(candidate_area, 1.0) * max(subject_area, 1.0)

    if valuation_type == "residential":
        rooms_delta = int(subject.get("rooms") or 0) - int(candidate.get("rooms") or 0)
        adjusted *= 1.0 + rooms_delta * 0.03
    else:
        subject_subtype = subject.get("commercial_subtype")
        candidate_subtype = candidate.get("commercial_subtype")
        if subject_subtype and candidate_subtype and subject_subtype != candidate_subtype:
            adjusted *= 0.96

    floor_delta = int(subject.get("floor") or 0) - int(candidate.get("floor") or 0)
    adjusted *= 1.0 + max(min(floor_delta, 4), -4) * 0.01

    subject_condition = subject.get("condition")
    candidate_condition = candidate.get("condition")
    if subject_condition and candidate_condition and subject_condition != candidate_condition:
        if subject_condition in ("renovated", "fitted_out") and candidate_condition in ("good", "shell_and_core"):
            adjusted *= 1.05
        elif subject_condition in ("good", "shell_and_core") and candidate_condition in ("renovated", "fitted_out"):
            adjusted *= 0.95

    return max(adjusted, 1_000_000.0)


def weighted_median(values: list[float], weights: list[float]) -> float:
    ordered = sorted(zip(values, weights), key=lambda item: item[0])
    threshold = sum(weights) / 2.0
    cumulative = 0.0
    for value, weight in ordered:
        cumulative += weight
        if cumulative >= threshold:
            return value
    return ordered[-1][0]


def empirical_quantile(values: list[float], q: float) -> float:
    ordered = sorted(values)
    if len(ordered) == 1:
        return ordered[0]
    index = max(0, min(len(ordered) - 1, round((len(ordered) - 1) * q)))
    return ordered[index]


def build_confidence_score(selected: list[dict[str, Any]], adjusted_prices: list[float]) -> float:
    average = sum(adjusted_prices) / max(len(adjusted_prices), 1)
    spread = max(adjusted_prices) - min(adjusted_prices)
    spread_ratio = spread / max(average, 1.0)
    density_bonus = min(len(selected), 7) * 0.05
    score = 0.45 + density_bonus - min(spread_ratio, 0.8) * 0.2
    return max(0.3, min(score, 0.92))


def build_factors(
    valuation_type: str,
    subject: dict[str, Any],
    selected: list[dict[str, Any]],
) -> list[dict[str, Any]]:
    factors: list[dict[str, Any]] = []

    districts = [item["raw"].get("district") for item in selected if item["raw"].get("district")]
    if subject.get("district") and districts:
        median_district = Counter(districts).most_common(1)[0][0]
        direction = "positive" if subject["district"] == median_district else "neutral"
        factors.append(
            {
                "name": "district",
                "direction": direction,
                "strength": 0.12 if direction == "positive" else 0.04,
                "description": "Район объекта сопоставлен с медианным профилем выбранных аналогов.",
            }
        )

    subject_area = float(subject.get("area_total") or 0.0)
    comp_areas = [float(item["raw"].get("area_total") or 0.0) for item in selected if item["raw"].get("area_total")]
    if subject_area and comp_areas:
        area_gap = (subject_area - median(comp_areas)) / max(subject_area, 1.0)
        factors.append(
            {
                "name": "area_total",
                "direction": "positive" if area_gap >= 0 else "negative",
                "strength": round(min(abs(area_gap), 0.25), 2),
                "description": "Площадь корректирует итоговую стоимость относительно типичных аналогов.",
            }
        )

    if valuation_type == "residential" and subject.get("rooms") is not None:
        comp_rooms = [int(item["raw"].get("rooms") or 0) for item in selected]
        room_gap = int(subject.get("rooms") or 0) - int(median(comp_rooms))
        factors.append(
            {
                "name": "rooms",
                "direction": "positive" if room_gap >= 0 else "negative",
                "strength": round(min(abs(room_gap) * 0.06, 0.18), 2),
                "description": "Количество комнат влияет на сегмент и ликвидность жилого объекта.",
            }
        )
    elif valuation_type == "commercial" and subject.get("commercial_subtype"):
        subtype_match = any(
            item["raw"].get("commercial_subtype") == subject.get("commercial_subtype") for item in selected
        )
        factors.append(
            {
                "name": "commercial_subtype",
                "direction": "positive" if subtype_match else "neutral",
                "strength": 0.10 if subtype_match else 0.03,
                "description": "Подтип коммерческого помещения учитывается при выборе аналогов.",
            }
        )

    if subject.get("condition"):
        factors.append(
            {
                "name": "condition",
                "direction": "positive"
                if subject.get("condition") in ("renovated", "fitted_out")
                else "neutral",
                "strength": 0.08,
                "description": "Состояние объекта влияет на корректировку цены относительно базы аналогов.",
            }
        )

    return factors[:4]


def build_data_source_summary(selected: list[dict[str, Any]]) -> str:
    by_source = Counter(item["raw"].get("source_name") or "unknown" for item in selected)
    chunks = [f"{source}: {count}" for source, count in sorted(by_source.items())]
    return "Локальная база аналогов, использованные источники: " + ", ".join(chunks)


def match_reason(valuation_type: str, subject: dict[str, Any], candidate: dict[str, Any]) -> str:
    reasons: list[str] = []
    if subject.get("district") and candidate.get("district") and subject["district"] == candidate["district"]:
        reasons.append("тот же район")
    if valuation_type == "residential" and subject.get("rooms") == candidate.get("rooms"):
        reasons.append("совпадает число комнат")
    if valuation_type == "commercial" and subject.get("commercial_subtype") == candidate.get("commercial_subtype"):
        reasons.append("совпадает подтип")
    if subject.get("condition") and candidate.get("condition") and subject["condition"] == candidate["condition"]:
        reasons.append("похожее состояние")
    if not reasons:
        reasons.append("близкие параметры площади и локации")
    return ", ".join(reasons)