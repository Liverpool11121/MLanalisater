from __future__ import annotations

import json
import math
from collections import Counter
from dataclasses import dataclass
from pathlib import Path
from statistics import median
from typing import Any, Iterable


NUMERIC_FEATURES = (
    "log_area_total",
    "rooms",
    "floor",
    "floors_total",
    "floor_ratio",
    "latitude",
    "longitude",
    "area_living_ratio",
    "area_kitchen_ratio",
    "year_built_age",
    "has_balcony",
    "has_elevator",
    "has_parking",
    "has_separate_entrance",
    "is_first_floor",
    "is_top_floor",
)

CATEGORICAL_FEATURES = (
    "property_type",
    "commercial_subtype",
    "district",
    "condition",
    "line_type",
    "usage_type",
)

MIN_PRICE = 1_000_000.0
DEFAULT_RESIDUAL_STD_LOG = 0.22


@dataclass(frozen=True)
class EncodedVector:
    values: list[float]
    names: list[str]


class TabularRidgeArtifact:
    """Small dependency-light tabular model for price-per-m2 inference.

    The model predicts log(price_per_m2), then converts it to total price with
    the subject area. It is intentionally simple enough to be trained and loaded
    without sklearn/catboost in the inference container.
    """

    def __init__(self, artifact_path: Path) -> None:
        self.artifact_path = artifact_path
        self.payload = json.loads(artifact_path.read_text(encoding="utf-8"))
        artifact_type = self.payload.get("artifact_type")
        if artifact_type != "tabular_ridge_log_price_per_m2":
            raise ValueError(f"unsupported tabular artifact type: {artifact_type!r}")

        self.valuation_type = str(self.payload["valuation_type"])
        self.intercept = float(self.payload["intercept"])
        self.weights = [float(value) for value in self.payload["weights"]]
        self.numeric_stats: dict[str, dict[str, float]] = self.payload["numeric_features"]
        self.categorical_values: dict[str, list[str]] = self.payload["categorical_features"]
        self.residual_std_log = max(
            float(self.payload.get("calibration", {}).get("residual_std_log", DEFAULT_RESIDUAL_STD_LOG)),
            0.06,
        )

    @property
    def model_name(self) -> str:
        return str(self.payload.get("model_name") or f"tabular_ridge_{self.valuation_type}_v1")

    @property
    def model_version(self) -> str:
        return str(self.payload.get("model_version") or "local")

    @property
    def feature_schema_version(self) -> str:
        return str(self.payload.get("feature_schema_version") or "v2")

    def predict(self, valuation_type: str, property_data: dict[str, Any]) -> dict[str, Any]:
        if valuation_type != self.valuation_type:
            raise ValueError(
                f"artifact valuation_type mismatch: expected {self.valuation_type}, got {valuation_type}"
            )

        encoded = encode_property(valuation_type, property_data, self.numeric_stats, self.categorical_values)
        if len(encoded.values) != len(self.weights):
            raise ValueError(
                f"artifact feature mismatch: got {len(encoded.values)} features, expected {len(self.weights)}"
            )

        log_price_per_m2 = self.intercept + sum(w * x for w, x in zip(self.weights, encoded.values))
        price_per_m2 = math.exp(clamp(log_price_per_m2, math.log(25_000.0), math.log(2_500_000.0)))
        area_total = clean_float(property_data.get("area_total")) or math.exp(
            self.numeric_stats["log_area_total"].get("default", math.log(45.0))
        )
        p50 = max(price_per_m2 * max(area_total, 1.0), MIN_PRICE)

        # 10/90 interval for normal residuals in log-space.
        z_10_90 = 1.2815515655446004
        p10 = max(math.exp(log_price_per_m2 - z_10_90 * self.residual_std_log) * area_total, MIN_PRICE)
        p90 = max(math.exp(log_price_per_m2 + z_10_90 * self.residual_std_log) * area_total, p50)

        confidence_score = confidence_from_payload(property_data, self.residual_std_log)
        factors = explain(encoded, self.weights, property_data)

        return {
            "model_name": self.model_name,
            "model_version": self.model_version,
            "feature_schema_version": self.feature_schema_version,
            "p10": round(min(p10, p50), 2),
            "p50": round(p50, 2),
            "p90": round(max(p90, p50), 2),
            "confidence_score": round(confidence_score, 2),
            "factors": factors,
            "summary": (
                "Оценка рассчитана табличной ridge-моделью по признакам объекта: "
                "площадь, этажность, география, состояние и тип помещения."
            ),
        }


def clean_float(value: Any) -> float | None:
    if value in (None, ""):
        return None
    try:
        result = float(value)
    except (TypeError, ValueError):
        return None
    if not math.isfinite(result):
        return None
    return result


def clean_bool(value: Any) -> float:
    if isinstance(value, bool):
        return 1.0 if value else 0.0
    if value in (1, "1", "true", "True", "yes", "да"):
        return 1.0
    return 0.0


def normalize_category(value: Any) -> str:
    if value in (None, ""):
        return "__missing__"
    text = str(value).strip().lower()
    if not text or text in {"nan", "none", "null"}:
        return "__missing__"
    return text


def build_raw_features(valuation_type: str, property_data: dict[str, Any]) -> dict[str, float | str]:
    area_total = max(clean_float(property_data.get("area_total")) or 0.0, 0.0)
    floor = clean_float(property_data.get("floor")) or 0.0
    floors_total = clean_float(property_data.get("floors_total")) or 0.0
    area_living = clean_float(property_data.get("area_living"))
    area_kitchen = clean_float(property_data.get("area_kitchen"))
    year_built = clean_float(property_data.get("year_built"))

    raw: dict[str, float | str] = {
        "log_area_total": math.log(max(area_total, 1.0)),
        "rooms": clean_float(property_data.get("rooms")) or 0.0,
        "floor": floor,
        "floors_total": floors_total,
        "floor_ratio": floor / floors_total if floor > 0 and floors_total > 0 else 0.0,
        "latitude": clean_float(property_data.get("latitude")) or 0.0,
        "longitude": clean_float(property_data.get("longitude")) or 0.0,
        "area_living_ratio": area_living / area_total if area_living and area_total else 0.0,
        "area_kitchen_ratio": area_kitchen / area_total if area_kitchen and area_total else 0.0,
        "year_built_age": max(0.0, 2026.0 - year_built) if year_built and year_built > 0 else 0.0,
        "has_balcony": clean_bool(property_data.get("has_balcony")),
        "has_elevator": clean_bool(property_data.get("has_elevator")),
        "has_parking": clean_bool(property_data.get("has_parking")),
        "has_separate_entrance": clean_bool(property_data.get("has_separate_entrance")),
        "is_first_floor": 1.0 if floor == 1 else 0.0,
        "is_top_floor": 1.0 if floor > 0 and floors_total > 0 and floor >= floors_total else 0.0,
    }
    for name in CATEGORICAL_FEATURES:
        raw[name] = normalize_category(property_data.get(name))

    # Commercial first-floor signal matters, but residential first floor is often a discount.
    if valuation_type == "commercial" and floor == 1:
        raw["is_first_floor"] = 1.0
    return raw


def encode_property(
    valuation_type: str,
    property_data: dict[str, Any],
    numeric_stats: dict[str, dict[str, float]],
    categorical_values: dict[str, list[str]],
) -> EncodedVector:
    raw = build_raw_features(valuation_type, property_data)
    values: list[float] = []
    names: list[str] = []

    for name in numeric_stats:
        stats = numeric_stats[name]
        raw_value = raw.get(name)
        value = float(raw_value) if isinstance(raw_value, (int, float)) else float(stats.get("default", 0.0))
        if value == 0.0 and name in {"latitude", "longitude", "log_area_total"}:
            value = float(stats.get("default", value))
        mean = float(stats.get("mean", 0.0))
        std = max(float(stats.get("std", 1.0)), 1e-9)
        values.append((value - mean) / std)
        names.append(name)

    for name, categories in categorical_values.items():
        category = str(raw.get(name) or "__missing__")
        for known_category in categories:
            values.append(1.0 if category == known_category else 0.0)
            names.append(f"{name}={known_category}")
        values.append(1.0 if category not in categories else 0.0)
        names.append(f"{name}=__other__")

    return EncodedVector(values=values, names=names)


def confidence_from_payload(property_data: dict[str, Any], residual_std_log: float) -> float:
    important_fields = (
        "area_total",
        "floor",
        "floors_total",
        "latitude",
        "longitude",
        "district",
        "property_type",
        "condition",
    )
    observed = sum(1 for field in important_fields if property_data.get(field) not in (None, ""))
    completeness = observed / len(important_fields)
    residual_penalty = min(residual_std_log, 0.45) * 0.45
    return max(0.35, min(0.9, 0.45 + completeness * 0.42 - residual_penalty))


def explain(encoded: EncodedVector, weights: list[float], property_data: dict[str, Any]) -> list[dict[str, Any]]:
    contributions = [(name, value * weight) for name, value, weight in zip(encoded.names, encoded.values, weights)]
    readable = []
    seen_groups: set[str] = set()
    for name, contribution in sorted(contributions, key=lambda item: abs(item[1]), reverse=True):
        if abs(contribution) < 0.01:
            continue
        group = name.split("=", 1)[0]
        if group in seen_groups:
            continue
        seen_groups.add(group)
        readable.append(
            {
                "name": group,
                "direction": "positive" if contribution > 0 else "negative",
                "strength": round(min(abs(contribution) / 0.35, 1.0), 2),
                "description": describe_feature(group, property_data),
            }
        )
        if len(readable) >= 4:
            break
    if not readable:
        readable.append(
            {
                "name": "baseline",
                "direction": "neutral",
                "strength": 0.0,
                "description": "Модель использовала базовый рыночный уровень, так как сильных отклоняющих признаков мало.",
            }
        )
    return readable


def describe_feature(name: str, property_data: dict[str, Any]) -> str:
    descriptions = {
        "log_area_total": "Площадь влияет на цену за квадратный метр и итоговую стоимость объекта.",
        "rooms": "Количество комнат задаёт жилой сегмент и ликвидность.",
        "floor": "Этаж влияет на спрос и применимую скидку или премию.",
        "floors_total": "Этажность дома отражает тип здания и класс предложения.",
        "floor_ratio": "Положение этажа внутри здания меняет воспринимаемое качество объекта.",
        "latitude": "География объекта влияет на локальный рыночный уровень.",
        "longitude": "География объекта влияет на локальный рыночный уровень.",
        "district": "Район объекта даёт локационную премию или дисконт.",
        "condition": "Состояние объекта влияет на ожидаемые вложения покупателя.",
        "property_type": "Тип объекта используется для сравнения внутри правильного сегмента.",
        "commercial_subtype": "Подтип коммерческой недвижимости влияет на спрос арендаторов и инвесторов.",
        "is_first_floor": "Первый этаж особенно важен для коммерческих помещений и street retail.",
        "is_top_floor": "Последний этаж может менять ликвидность объекта.",
    }
    return descriptions.get(name, "Признак заметно сдвинул модельную оценку относительно базового уровня.")


def clamp(value: float, low: float, high: float) -> float:
    return max(low, min(high, value))


def fit_numeric_stats(rows: Iterable[dict[str, Any]], valuation_type: str) -> dict[str, dict[str, float]]:
    values_by_feature: dict[str, list[float]] = {name: [] for name in NUMERIC_FEATURES}
    for row in rows:
        raw = build_raw_features(valuation_type, row)
        for name in NUMERIC_FEATURES:
            value = raw.get(name)
            if isinstance(value, (int, float)) and math.isfinite(float(value)):
                values_by_feature[name].append(float(value))

    stats: dict[str, dict[str, float]] = {}
    for name, values in values_by_feature.items():
        if not values:
            values = [0.0]
        default = float(median(values))
        mean = sum(values) / len(values)
        variance = sum((value - mean) ** 2 for value in values) / max(len(values) - 1, 1)
        stats[name] = {
            "default": default,
            "mean": mean,
            "std": max(math.sqrt(variance), 1e-6),
        }
    return stats


def fit_categorical_values(
    rows: Iterable[dict[str, Any]],
    min_count: int = 25,
    max_categories_per_feature: int = 32,
) -> dict[str, list[str]]:
    counters: dict[str, Counter[str]] = {name: Counter() for name in CATEGORICAL_FEATURES}
    for row in rows:
        for name in CATEGORICAL_FEATURES:
            counters[name][normalize_category(row.get(name))] += 1

    categories: dict[str, list[str]] = {}
    for name, counter in counters.items():
        categories[name] = [
            value
            for value, count in counter.most_common(max_categories_per_feature)
            if count >= min_count and value != "__missing__"
        ]
    return categories
