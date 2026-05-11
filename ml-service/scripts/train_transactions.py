from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Any

import joblib
import numpy as np
import pandas as pd
from sklearn.compose import ColumnTransformer, TransformedTargetRegressor
from sklearn.ensemble import GradientBoostingRegressor, RandomForestRegressor
from sklearn.impute import SimpleImputer
from sklearn.linear_model import Ridge
from sklearn.metrics import mean_absolute_error, mean_absolute_percentage_error, r2_score
from sklearn.model_selection import train_test_split
from sklearn.pipeline import Pipeline
from sklearn.preprocessing import FunctionTransformer, OneHotEncoder, StandardScaler


ROOT_DIR = Path(__file__).resolve().parents[2]
ML_SERVICE_DIR = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ML_SERVICE_DIR))

from app.services.transaction_features import CATEGORICAL_FEATURES, FEATURE_COLUMNS, NUMERIC_FEATURES, to_string_frame

ARTIFACT_DIR = Path(__file__).resolve().parents[1] / "artifacts"
DATASET_PATH = ROOT_DIR / "dataset_24_46_reg78.csv"
FEATURE_SCHEMA_VERSION = "tx_v1"
MODEL_VERSION = "2026-05-07"


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--dataset", type=Path, default=DATASET_PATH)
    parser.add_argument("--max-rows", type=int, default=0)
    args = parser.parse_args()

    ARTIFACT_DIR.mkdir(parents=True, exist_ok=True)
    frame = load_training_frame(args.dataset)
    if args.max_rows and len(frame) > args.max_rows:
        frame = frame.sample(args.max_rows, random_state=20260507)

    x = frame[FEATURE_COLUMNS]
    y = frame["deal_price"].astype(float)
    x_train, x_valid, y_train, y_valid = train_test_split(x, y, test_size=0.18, random_state=20260507)

    manifest_models: list[dict[str, Any]] = []
    for model_id, display_name, estimator in model_specs():
        pipeline = TransformedTargetRegressor(
            regressor=Pipeline(
                steps=[
                    ("features", build_preprocessor(scale_numeric=model_id == "tx_ridge_v1")),
                    ("model", estimator),
                ]
            ),
            func=np.log1p,
            inverse_func=np.expm1,
        )
        pipeline.fit(x_train, y_train)
        predictions = np.clip(pipeline.predict(x_valid), 1_000_000.0, 1_000_000_000.0)
        residuals = (y_valid.to_numpy(dtype=float) - predictions) / np.maximum(predictions, 1.0)
        metrics = {
            "mae": round(float(mean_absolute_error(y_valid, predictions)), 2),
            "mape": round(float(mean_absolute_percentage_error(y_valid, predictions)), 4),
            "r2": round(float(r2_score(y_valid, predictions)), 4),
            "residual_q10": round(float(np.quantile(residuals, 0.10)), 4),
            "residual_q90": round(float(np.quantile(residuals, 0.90)), 4),
            "train_rows": int(len(x_train)),
            "valid_rows": int(len(x_valid)),
        }

        artifact_name = f"{model_id}.joblib"
        joblib.dump(
            {
                "pipeline": pipeline,
                "feature_columns": FEATURE_COLUMNS,
                "residual_q10": metrics["residual_q10"],
                "residual_q90": metrics["residual_q90"],
                "metrics": metrics,
            },
            ARTIFACT_DIR / artifact_name,
        )
        manifest_models.append(
            {
                "id": model_id,
                "display_name": display_name,
                "valuation_types": ["residential", "commercial"],
                "model_name": model_id,
                "model_version": MODEL_VERSION,
                "feature_schema_version": FEATURE_SCHEMA_VERSION,
                "runtime": "sklearn_artifact",
                "valuation_method": "transaction_model_v1",
                "artifact_path": artifact_name,
                "description": "Sklearn model trained on cleaned transaction registry rows from dataset_24_46_reg78.csv.",
                "metrics": metrics,
                "is_default": False,
            }
        )
        print(f"saved {artifact_name}: {metrics}")

    manifest = {
        "default_model_id": "comparables_v1",
        "feature_schema_version": FEATURE_SCHEMA_VERSION,
        "models": manifest_models,
    }
    (ARTIFACT_DIR / "model_manifest.json").write_text(
        json.dumps(manifest, ensure_ascii=False, indent=2),
        encoding="utf-8",
    )


def load_training_frame(path: Path) -> pd.DataFrame:
    raw = pd.read_csv(path, sep=";", dtype=str, encoding="utf-8-sig", on_bad_lines="skip")
    frame = pd.DataFrame(
        {
            "deal_price": numeric(raw.get("deal_price")),
            "area_total": numeric(raw.get("area")),
            "rooms": numeric(raw.get("number")),
            "floor": numeric(raw.get("floor")),
            "floors_total": 0.0,
            "year_built": numeric(raw.get("year_build")),
            "district": raw.get("district", "").fillna("").where(raw.get("district", "").fillna("") != "", raw.get("city", "").fillna("")),
            "valuation_type": raw.get("realestate_type_code", "").fillna("").map(map_valuation_type),
            "property_type": raw.get("realestate_type_code", "").fillna("").map(map_property_type),
            "commercial_subtype": raw.get("purpose_code", "").fillna("").map(map_commercial_subtype),
            "condition": "",
        }
    )

    frame = frame.replace([np.inf, -np.inf], np.nan)
    frame = frame.dropna(subset=["deal_price", "area_total"])
    frame = frame[
        (frame["deal_price"] >= 100_000)
        & (frame["deal_price"] <= 300_000_000)
        & (frame["area_total"] >= 5)
        & (frame["area_total"] <= 2_000)
    ]
    price_per_m2 = frame["deal_price"] / frame["area_total"]
    frame = frame[(price_per_m2 >= 10_000) & (price_per_m2 <= 2_500_000)]
    frame["floor"] = frame["floor"].fillna(0).clip(0, 100)
    frame["rooms"] = frame["rooms"].fillna(0).clip(0, 20)
    frame["year_built"] = frame["year_built"].fillna(0)
    frame.loc[(frame["year_built"] < 1700) | (frame["year_built"] > 2035), "year_built"] = 0
    frame["district"] = frame["district"].fillna("").astype(str).str.strip()
    frame["condition"] = frame["condition"].fillna("")
    return frame[FEATURE_COLUMNS + ["deal_price"]]


def model_specs():
    return [
        ("tx_ridge_v1", "Transaction Ridge v1", Ridge(alpha=12.0)),
        (
            "tx_random_forest_v1",
            "Transaction Random Forest v1",
            RandomForestRegressor(
                n_estimators=90,
                max_depth=18,
                min_samples_leaf=5,
                random_state=20260507,
                n_jobs=1,
            ),
        ),
        (
            "tx_gradient_boosting_v1",
            "Transaction Gradient Boosting v1",
            GradientBoostingRegressor(
                n_estimators=220,
                learning_rate=0.07,
                max_depth=4,
                min_samples_leaf=8,
                random_state=20260507,
            ),
        ),
    ]


def build_preprocessor(scale_numeric: bool) -> ColumnTransformer:
    numeric_steps: list[tuple[str, Any]] = [("imputer", SimpleImputer(strategy="median"))]
    if scale_numeric:
        numeric_steps.append(("scaler", StandardScaler()))

    categorical_pipeline = Pipeline(
        steps=[
            ("imputer", SimpleImputer(strategy="most_frequent")),
            ("to_string", FunctionTransformer(to_string_frame, feature_names_out="one-to-one")),
            ("onehot", OneHotEncoder(handle_unknown="infrequent_if_exist", min_frequency=25, sparse_output=False)),
        ]
    )
    return ColumnTransformer(
        transformers=[
            ("numeric", Pipeline(numeric_steps), NUMERIC_FEATURES),
            ("categorical", categorical_pipeline, CATEGORICAL_FEATURES),
        ],
        remainder="drop",
    )


def numeric(series: pd.Series | None) -> pd.Series:
    if series is None:
        return pd.Series(dtype=float)
    return pd.to_numeric(series.astype(str).str.replace(",", ".", regex=False).str.replace(" ", "", regex=False), errors="coerce")


def map_valuation_type(value: str) -> str:
    return "residential" if value == "002001003000" else "commercial"


def map_property_type(value: str) -> str:
    return "apartment" if value == "002001003000" else "commercial_unit"


def map_commercial_subtype(value: str) -> str:
    if value in {"204001000000", "204002000000"}:
        return "retail"
    if value in {"206001000000", "206002000000"}:
        return "free_use"
    return ""


if __name__ == "__main__":
    main()
