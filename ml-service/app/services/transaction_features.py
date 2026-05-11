from __future__ import annotations


NUMERIC_FEATURES = ["area_total", "rooms", "floor", "floors_total", "year_built"]
CATEGORICAL_FEATURES = [
    "valuation_type",
    "property_type",
    "commercial_subtype",
    "district",
    "condition",
]
FEATURE_COLUMNS = NUMERIC_FEATURES + CATEGORICAL_FEATURES


def to_string_frame(value):
    return value.astype(str)
