from __future__ import annotations

import argparse
import csv
import hashlib
import json
import math
import sys
from datetime import date
from pathlib import Path
from typing import Any

import numpy as np

ML_SERVICE_DIR = Path(__file__).resolve().parents[1]
REPO_ROOT = ML_SERVICE_DIR.parent
sys.path.insert(0, str(ML_SERVICE_DIR))

from app.services.tabular_ridge import (  # noqa: E402
    CATEGORICAL_FEATURES,
    MIN_PRICE,
    build_raw_features,
    clean_float,
    encode_property,
    fit_categorical_values,
    fit_numeric_stats,
)


def main() -> None:
    parser = argparse.ArgumentParser(description="Train dependency-light ridge models for SPB real-estate valuation.")
    parser.add_argument(
        "--data",
        type=Path,
        default=REPO_ROOT / "seed" / "new.csv",
        help="CSV with normalized listings. Defaults to seed/new.csv.",
    )
    parser.add_argument(
        "--fallback-data",
        type=Path,
        default=REPO_ROOT / "seed" / "market_listings.csv",
        help="Used if --data does not exist.",
    )
    parser.add_argument("--out", type=Path, default=ML_SERVICE_DIR / "artifacts")
    parser.add_argument("--ridge-alpha", type=float, default=8.0)
    parser.add_argument("--min-price", type=float, default=MIN_PRICE)
    parser.add_argument("--min-category-count", type=int, default=25)
    parser.add_argument("--max-categories", type=int, default=32)
    parser.add_argument(
        "--max-rows-per-type",
        type=int,
        default=80_000,
        help="Deterministic training cap per valuation type; keeps local training fast.",
    )
    args = parser.parse_args()

    data_path = args.data if args.data.exists() else args.fallback_data
    rows = load_rows(data_path, min_price=args.min_price)
    if not rows:
        raise SystemExit(f"No valid rows found in {data_path}")

    args.out.mkdir(parents=True, exist_ok=True)
    for valuation_type in ("residential", "commercial"):
        subset = [row for row in rows if row.get("valuation_type") == valuation_type]
        if len(subset) < 50:
            print(f"skip {valuation_type}: only {len(subset)} rows")
            continue
        subset = deterministic_cap(subset, args.max_rows_per_type)
        artifact, metrics = train_one(
            valuation_type=valuation_type,
            rows=subset,
            ridge_alpha=args.ridge_alpha,
            min_category_count=args.min_category_count,
            max_categories=args.max_categories,
        )
        target_path = args.out / f"tabular_ridge_{valuation_type}_v1.json"
        target_path.write_text(json.dumps(artifact, indent=2, ensure_ascii=False), encoding="utf-8")
        print(f"saved {target_path}")
        print(json.dumps(metrics, indent=2, ensure_ascii=False))


def deterministic_cap(rows: list[dict[str, Any]], limit: int) -> list[dict[str, Any]]:
    if limit <= 0 or len(rows) <= limit:
        return rows
    return sorted(
        rows,
        key=lambda row: hashlib.sha1(str(row.get("listing_id") or "").encode("utf-8")).hexdigest(),
    )[:limit]


def load_rows(path: Path, min_price: float) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    with path.open("r", encoding="utf-8-sig", newline="") as handle:
        reader = csv.DictReader(handle)
        for raw in reader:
            row = normalize_row(raw)
            price = clean_float(row.get("listing_price"))
            area = clean_float(row.get("area_total"))
            valuation_type = row.get("valuation_type")
            if valuation_type not in {"residential", "commercial"}:
                continue
            if not price or price < min_price or not area or area <= 5:
                continue
            price_per_m2 = price / area
            if price_per_m2 < 20_000 or price_per_m2 > 2_500_000:
                continue
            rows.append(row)
    return rows


def normalize_row(raw: dict[str, Any]) -> dict[str, Any]:
    row = {key: empty_to_none(value) for key, value in raw.items()}
    for key in (
        "latitude",
        "longitude",
        "area_total",
        "area_living",
        "area_kitchen",
        "rooms",
        "floor",
        "floors_total",
        "year_built",
        "listing_price",
    ):
        if key in row:
            row[key] = clean_float(row[key])
    return row


def empty_to_none(value: Any) -> Any:
    if value is None:
        return None
    text = str(value).strip()
    if not text or text.lower() in {"nan", "none", "null"}:
        return None
    return text


def train_one(
    valuation_type: str,
    rows: list[dict[str, Any]],
    ridge_alpha: float,
    min_category_count: int,
    max_categories: int,
) -> tuple[dict[str, Any], dict[str, Any]]:
    train_rows, valid_rows = split_rows(rows)
    numeric_stats = fit_numeric_stats(train_rows, valuation_type)
    categorical_values = fit_categorical_values(
        train_rows,
        min_count=min_category_count,
        max_categories_per_feature=max_categories,
    )
    x_train, feature_names = build_matrix(valuation_type, train_rows, numeric_stats, categorical_values)
    y_train = build_target(train_rows)
    coefficients = fit_ridge(x_train, y_train, ridge_alpha)

    train_pred = predict_matrix(x_train, coefficients)
    x_valid, _ = build_matrix(valuation_type, valid_rows, numeric_stats, categorical_values)
    y_valid = build_target(valid_rows)
    valid_pred = predict_matrix(x_valid, coefficients)

    train_metrics = evaluate_log_price_per_m2(train_rows, y_train, train_pred)
    valid_metrics = evaluate_log_price_per_m2(valid_rows, y_valid, valid_pred)
    residual_std_log = float(np.std(y_valid - valid_pred)) if len(valid_rows) else float(np.std(y_train - train_pred))

    artifact = {
        "artifact_type": "tabular_ridge_log_price_per_m2",
        "valuation_type": valuation_type,
        "model_name": f"tabular_ridge_{valuation_type}_v1",
        "model_version": date.today().isoformat(),
        "feature_schema_version": "v2",
        "target": "log_price_per_m2",
        "numeric_features": numeric_stats,
        "categorical_features": categorical_values,
        "feature_names": feature_names,
        "intercept": float(coefficients[0]),
        "weights": [float(value) for value in coefficients[1:]],
        "data_period": data_period(rows),
        "calibration": {
            "residual_std_log": max(residual_std_log, 0.06),
            "n_train": len(train_rows),
            "n_valid": len(valid_rows),
            "train": train_metrics,
            "valid": valid_metrics,
        },
    }
    metrics = {
        "valuation_type": valuation_type,
        "n_train": len(train_rows),
        "n_valid": len(valid_rows),
        "features": len(feature_names),
        "train": train_metrics,
        "valid": valid_metrics,
    }
    return artifact, metrics


def data_period(rows: list[dict[str, Any]]) -> dict[str, str | None]:
    dates = []
    for row in rows:
        raw = row.get("observed_at")
        if raw:
            text = str(raw)[:10]
            if len(text) == 10:
                dates.append(text)
    if not dates:
        return {"start": None, "end": None}
    return {"start": min(dates), "end": max(dates)}


def split_rows(rows: list[dict[str, Any]]) -> tuple[list[dict[str, Any]], list[dict[str, Any]]]:
    train: list[dict[str, Any]] = []
    valid: list[dict[str, Any]] = []
    for index, row in enumerate(rows):
        key = str(row.get("listing_id") or index).encode("utf-8")
        bucket = int(hashlib.sha1(key).hexdigest()[:8], 16) % 10
        if bucket < 8:
            train.append(row)
        else:
            valid.append(row)
    if not valid and len(train) > 10:
        valid = train[-max(1, len(train) // 5):]
        train = train[:-len(valid)]
    return train, valid


def build_matrix(
    valuation_type: str,
    rows: list[dict[str, Any]],
    numeric_stats: dict[str, dict[str, float]],
    categorical_values: dict[str, list[str]],
) -> tuple[np.ndarray, list[str]]:
    encoded_rows = [encode_property(valuation_type, row, numeric_stats, categorical_values) for row in rows]
    if not encoded_rows:
        return np.empty((0, 1), dtype=float), []
    x = np.array([row.values for row in encoded_rows], dtype=float)
    return np.column_stack([np.ones(len(x)), x]), encoded_rows[0].names


def build_target(rows: list[dict[str, Any]]) -> np.ndarray:
    values = []
    for row in rows:
        price = clean_float(row.get("listing_price")) or MIN_PRICE
        area = clean_float(row.get("area_total")) or 1.0
        values.append(math.log(max(price / max(area, 1.0), 20_000.0)))
    return np.array(values, dtype=float)


def fit_ridge(x: np.ndarray, y: np.ndarray, alpha: float) -> np.ndarray:
    regularization = np.eye(x.shape[1], dtype=float) * alpha
    regularization[0, 0] = 0.0  # intercept should not be regularized
    return np.linalg.solve(x.T @ x + regularization, x.T @ y)


def predict_matrix(x: np.ndarray, coefficients: np.ndarray) -> np.ndarray:
    return x @ coefficients


def evaluate_log_price_per_m2(rows: list[dict[str, Any]], y_true: np.ndarray, y_pred: np.ndarray) -> dict[str, float]:
    if len(rows) == 0:
        return {"rmse_log": 0.0, "mape_total": 0.0, "median_ape_total": 0.0}
    true_total = []
    pred_total = []
    for row, log_true, log_pred in zip(rows, y_true, y_pred):
        area = clean_float(row.get("area_total")) or 1.0
        true_total.append(math.exp(float(log_true)) * area)
        pred_total.append(math.exp(float(log_pred)) * area)
    true_np = np.array(true_total, dtype=float)
    pred_np = np.array(pred_total, dtype=float)
    ape = np.abs(pred_np - true_np) / np.maximum(true_np, 1.0)
    return {
        "rmse_log": round(float(np.sqrt(np.mean((y_true - y_pred) ** 2))), 4),
        "mape_total": round(float(np.mean(ape)), 4),
        "median_ape_total": round(float(np.median(ape)), 4),
    }


if __name__ == "__main__":
    main()
