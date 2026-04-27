from __future__ import annotations

from typing import Any


DISTRICT_MULTIPLIER = {
    "central": 1.18,
    "petrogradsky": 1.14,
    "primorsky": 1.10,
    "moskovsky": 1.06,
}

CONDITION_MULTIPLIER = {
    "renovated": 1.07,
    "good": 1.03,
    "fitted_out": 1.05,
    "shell_and_core": 0.96,
}

COMMERCIAL_SUBTYPE_MULTIPLIER = {
    "retail": 1.09,
    "office": 1.03,
    "free_use": 1.00,
}


def build_stub_prediction(
    valuation_type: str,
    property_data: dict[str, Any],
    model_name: str,
    model_version: str,
    feature_schema_version: str,
) -> dict[str, Any]:
    area_total = float(property_data.get("area_total") or 35.0)
    district = str(property_data.get("district") or "").strip().lower()
    condition = str(property_data.get("condition") or "").strip().lower()
    rooms = int(property_data.get("rooms") or 0)
    floor = int(property_data.get("floor") or 0)
    subtype = str(property_data.get("commercial_subtype") or "").strip().lower()

    if valuation_type == "residential":
        base_price_per_m2 = 200_000.0
    elif valuation_type == "commercial":
        base_price_per_m2 = 165_000.0
    else:
        raise ValueError("unsupported valuation_type")

    district_multiplier = DISTRICT_MULTIPLIER.get(district, 1.0)
    condition_multiplier = CONDITION_MULTIPLIER.get(condition, 1.0)
    rooms_multiplier = 1.0 + min(max(rooms - 1, 0), 3) * 0.02
    commercial_multiplier = COMMERCIAL_SUBTYPE_MULTIPLIER.get(subtype, 1.0)
    floor_multiplier = 1.08 if valuation_type == "commercial" and floor == 1 else 1.0

    p50 = (
        area_total
        * base_price_per_m2
        * district_multiplier
        * condition_multiplier
        * rooms_multiplier
        * commercial_multiplier
        * floor_multiplier
    )
    p10 = p50 * 0.92
    p90 = p50 * 1.08

    observed_fields = sum(
        1
        for key in ("area_total", "district", "condition", "rooms", "floor")
        if property_data.get(key) not in (None, "")
    )
    confidence_score = min(0.55 + observed_fields*0.06, 0.9)

    factors: list[dict[str, Any]] = []
    if district_multiplier != 1.0:
        factors.append(
            {
                "name": "district",
                "direction": "positive" if district_multiplier > 1 else "negative",
                "strength": round(abs(district_multiplier - 1.0), 2),
                "description": "Location premium or discount from district profile.",
            }
        )
    if condition_multiplier != 1.0:
        factors.append(
            {
                "name": "condition",
                "direction": "positive" if condition_multiplier > 1 else "negative",
                "strength": round(abs(condition_multiplier - 1.0), 2),
                "description": "Property condition changes expected market price.",
            }
        )
    if valuation_type == "commercial" and commercial_multiplier != 1.0:
        factors.append(
            {
                "name": "commercial_subtype",
                "direction": "positive" if commercial_multiplier > 1 else "negative",
                "strength": round(abs(commercial_multiplier - 1.0), 2),
                "description": "Commercial subtype affects street and tenant demand.",
            }
        )
    if valuation_type == "residential" and rooms_multiplier != 1.0:
        factors.append(
            {
                "name": "rooms",
                "direction": "positive",
                "strength": round(abs(rooms_multiplier - 1.0), 2),
                "description": "Room count shifts the residential segment baseline.",
            }
        )

    if not factors:
        factors.append(
            {
                "name": "baseline",
                "direction": "neutral",
                "strength": 0.0,
                "description": "Stub model used baseline assumptions because little detail was provided.",
            }
        )

    summary = (
        "Stub model returned a deterministic valuation interval based on area, "
        "location, condition, and subtype or room-count adjustments."
    )

    return {
        "model_name": model_name,
        "model_version": model_version,
        "feature_schema_version": feature_schema_version,
        "p10": round(p10, 2),
        "p50": round(p50, 2),
        "p90": round(p90, 2),
        "confidence_score": round(confidence_score, 2),
        "factors": factors,
        "summary": summary,
    }

