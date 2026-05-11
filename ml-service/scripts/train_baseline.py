from __future__ import annotations

import json
from pathlib import Path

import numpy as np

from app.services.feature_engineering import build_features


ARTIFACT_DIR = Path(__file__).resolve().parents[1] / "artifacts"


def main() -> None:
    ARTIFACT_DIR.mkdir(parents=True, exist_ok=True)
    train_and_save("residential")
    train_and_save("commercial")


def train_and_save(valuation_type: str) -> None:
    rng = np.random.default_rng(seed=20260327 if valuation_type == "residential" else 20260328)
    rows = []
    targets = []
    feature_names: list[str] | None = None

    districts = ["central", "petrogradsky", "primorsky", "moskovsky", "frunzensky"]
    conditions = ["renovated", "good", "fitted_out", "shell_and_core"]
    subtypes = ["retail", "office", "free_use", ""]

    for _ in range(500):
        area_total = float(rng.uniform(22, 140) if valuation_type == "residential" else rng.uniform(35, 260))
        rooms = int(rng.integers(1, 5) if valuation_type == "residential" else 0)
        floor = int(rng.integers(1, 18))
        floors_total = int(max(floor, int(rng.integers(5, 26))))
        property_data = {
            "district": districts[int(rng.integers(0, len(districts)))],
            "condition": conditions[int(rng.integers(0, len(conditions)))],
            "commercial_subtype": subtypes[int(rng.integers(0, len(subtypes)))],
            "area_total": area_total,
            "rooms": rooms,
            "floor": floor,
            "floors_total": floors_total,
        }
        features = build_features(valuation_type, property_data)
        feature_names = feature_names or list(features.keys())
        rows.append([features[name] for name in feature_names])
        targets.append(simulated_target(valuation_type, features, rng))

    x = np.array(rows, dtype=float)
    y = np.array(targets, dtype=float)
    x_augmented = np.column_stack([np.ones(len(x)), x])
    coefficients, _, _, _ = np.linalg.lstsq(x_augmented, y, rcond=None)
    predictions = x_augmented @ coefficients
    residual_std = float(np.std((y - predictions) / np.maximum(predictions, 1.0)))

    payload = {
        "valuation_type": valuation_type,
        "intercept": float(coefficients[0]),
        "weights": {
            name: float(coefficients[index + 1])
            for index, name in enumerate(feature_names or [])
        },
        "residual_std": max(residual_std, 0.05),
    }
    target_path = ARTIFACT_DIR / f"linear_{valuation_type}_v1.json"
    target_path.write_text(json.dumps(payload, indent=2), encoding="utf-8")
    print(f"saved {target_path}")


def simulated_target(valuation_type: str, features: dict[str, float], rng: np.random.Generator) -> float:
    if valuation_type == "residential":
        base_price_per_m2 = 205_000.0
        rooms_multiplier = 1.0 + min(max(features["rooms"] - 1.0, 0.0), 3.0) * 0.02
        raw = (
            features["bias_area_total"]
            * base_price_per_m2
            * features["district_score"]
            * features["condition_score"]
            * rooms_multiplier
        )
    else:
        base_price_per_m2 = 168_000.0
        raw = (
            features["bias_area_total"]
            * base_price_per_m2
            * features["district_score"]
            * features["condition_score"]
            * features["commercial_subtype_score"]
            * (1.08 if features["is_first_floor_commercial"] else 1.0)
        )
    noise = float(rng.normal(0.0, raw * 0.04))
    return max(raw + noise, 1_000_000.0)


if __name__ == "__main__":
    main()
