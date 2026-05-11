from __future__ import annotations

import sys
from pathlib import Path

try:
    from catboost import CatBoostRegressor
except Exception as error:  # pragma: no cover - depends on local environment
    raise SystemExit(
        "catboost is not installed in the active Python environment. "
        "Install catboost first, then rerun this training script."
    ) from error

import numpy as np

from app.services.feature_engineering import build_features


ARTIFACT_DIR = Path(__file__).resolve().parents[1] / "artifacts"


def main() -> None:
    ARTIFACT_DIR.mkdir(parents=True, exist_ok=True)
    for valuation_type in ("residential", "commercial"):
        train_and_save(valuation_type)


def train_and_save(valuation_type: str) -> None:
    rng = np.random.default_rng(seed=20260329 if valuation_type == "residential" else 20260330)
    rows = []
    targets = []
    districts = ["central", "petrogradsky", "primorsky", "moskovsky", "frunzensky"]
    conditions = ["renovated", "good", "fitted_out", "shell_and_core"]
    subtypes = ["retail", "office", "free_use", ""]

    for _ in range(750):
        property_data = {
            "district": districts[int(rng.integers(0, len(districts)))],
            "condition": conditions[int(rng.integers(0, len(conditions)))],
            "commercial_subtype": subtypes[int(rng.integers(0, len(subtypes)))],
            "area_total": float(rng.uniform(22, 140) if valuation_type == "residential" else rng.uniform(35, 260)),
            "rooms": int(rng.integers(1, 5) if valuation_type == "residential" else 0),
            "floor": int(rng.integers(1, 18)),
            "floors_total": int(rng.integers(5, 26)),
        }
        features = build_features(valuation_type, property_data)
        rows.append([
            features["bias_area_total"],
            features["rooms"],
            features["floor"],
            features["floors_total"],
            features["district_score"],
            features["condition_score"],
            features["commercial_subtype_score"],
            features["is_commercial"],
            features["is_first_floor_commercial"],
        ])
        targets.append(simulated_target(valuation_type, features, rng))

    model = CatBoostRegressor(
        iterations=200,
        depth=6,
        learning_rate=0.08,
        loss_function="RMSE",
        verbose=False,
    )
    model.fit(np.array(rows), np.array(targets))
    target_path = ARTIFACT_DIR / f"catboost_{valuation_type}_v1.cbm"
    model.save_model(str(target_path))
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
