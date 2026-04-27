from __future__ import annotations

from typing import Any


DISTRICT_SCORE = {
    "central": 1.18,
    "petrogradsky": 1.14,
    "primorsky": 1.10,
    "moskovsky": 1.06,
}

CONDITION_SCORE = {
    "renovated": 1.07,
    "good": 1.03,
    "fitted_out": 1.05,
    "shell_and_core": 0.96,
}

COMMERCIAL_SUBTYPE_SCORE = {
    "retail": 1.09,
    "office": 1.03,
    "free_use": 1.00,
}


def build_features(valuation_type: str, property_data: dict[str, Any]) -> dict[str, float]:
    district = str(property_data.get("district") or "").strip().lower()
    condition = str(property_data.get("condition") or "").strip().lower()
    subtype = str(property_data.get("commercial_subtype") or "").strip().lower()

    area_total = float(property_data.get("area_total") or 0.0)
    rooms = float(property_data.get("rooms") or 0.0)
    floor = float(property_data.get("floor") or 0.0)
    floors_total = float(property_data.get("floors_total") or 0.0)

    return {
        "bias_area_total": area_total,
        "rooms": rooms,
        "floor": floor,
        "floors_total": floors_total,
        "district_score": DISTRICT_SCORE.get(district, 1.0),
        "condition_score": CONDITION_SCORE.get(condition, 1.0),
        "commercial_subtype_score": COMMERCIAL_SUBTYPE_SCORE.get(subtype, 1.0),
        "is_commercial": 1.0 if valuation_type == "commercial" else 0.0,
        "is_first_floor_commercial": 1.0 if valuation_type == "commercial" and floor == 1 else 0.0,
    }


def observed_feature_count(property_data: dict[str, Any]) -> int:
    return sum(
        1
        for key in (
            "area_total",
            "district",
            "condition",
            "rooms",
            "floor",
            "floors_total",
            "commercial_subtype",
        )
        if property_data.get(key) not in (None, "")
    )
