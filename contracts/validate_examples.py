from __future__ import annotations

import json
from pathlib import Path


ROOT = Path(__file__).resolve().parent / "examples"


def load(name: str) -> dict:
    with (ROOT / name).open("r", encoding="utf-8") as file:
        return json.load(file)


def assert_keys(payload: dict, required: set[str], name: str) -> None:
    missing = required - payload.keys()
    if missing:
        raise AssertionError(f"{name} is missing keys: {sorted(missing)}")


def main() -> None:
    public_request = load("public-by-payload-request.json")
    public_response = load("public-by-payload-response.json")
    ml_request = load("ml-predict-request.json")
    ml_response = load("ml-predict-response.json")

    assert_keys(public_request, {"valuation_type", "property"}, "public request")
    assert_keys(
        public_response,
        {
            "valuation_id",
            "valuation_type",
            "valuation_method",
            "model_name",
            "model_version",
            "feature_schema_version",
            "p10",
            "p50",
            "p90",
            "confidence_score",
            "factors",
            "summary",
            "comparables",
            "data_source_summary",
            "created_at",
        },
        "public response",
    )
    assert_keys(
        ml_request,
        {"contract_version", "valuation_type", "property", "context", "candidate_pool"},
        "ml request",
    )
    assert_keys(
        ml_response,
        {
            "valuation_method",
            "model_name",
            "model_version",
            "feature_schema_version",
            "p10",
            "p50",
            "p90",
            "confidence_score",
            "factors",
            "summary",
            "comparables",
            "data_source_summary",
        },
        "ml response",
    )

    print("contract examples are valid")


if __name__ == "__main__":
    main()
