from __future__ import annotations

from typing import Literal

from pydantic import BaseModel, Field

ValuationType = Literal["residential", "commercial"]
SourceName = Literal["manual", "avito", "cian", "batch", "sberbank_ast"]


class PropertyPayload(BaseModel):
    class Config:
        extra = "allow"

    property_type: str | None = None
    commercial_subtype: str | None = None
    address: str | None = None
    district: str | None = None
    latitude: float | None = None
    longitude: float | None = None
    area_total: float | None = None
    area_living: float | None = None
    area_kitchen: float | None = None
    rooms: int | None = None
    floor: int | None = None
    floors_total: int | None = None
    year_built: int | None = None
    condition: str | None = None
    has_balcony: bool | None = None
    has_elevator: bool | None = None
    has_parking: bool | None = None
    has_separate_entrance: bool | None = None
    line_type: str | None = None
    usage_type: str | None = None
    listing_price: float | None = None


class PredictionContext(BaseModel):
    source: SourceName
    job_id: str | None = None
    request_id: str | None = None


class PredictRequest(BaseModel):
    contract_version: str = Field(min_length=1)
    model_id: str | None = None
    valuation_type: ValuationType
    property: PropertyPayload
    context: PredictionContext
    candidate_pool: list["MarketListingPayload"] = Field(default_factory=list)


class MarketListingPayload(BaseModel):
    listing_id: str
    valuation_type: ValuationType
    source_name: SourceName
    source_url: str | None = None
    property_type: str | None = None
    commercial_subtype: str | None = None
    address: str | None = None
    district: str | None = None
    latitude: float | None = None
    longitude: float | None = None
    area_total: float | None = None
    rooms: int | None = None
    floor: int | None = None
    floors_total: int | None = None
    condition: str | None = None
    listing_price: float | None = None
    observed_at: str | None = None


class Factor(BaseModel):
    name: str
    direction: Literal["positive", "negative", "neutral"]
    strength: float
    description: str


class Comparable(BaseModel):
    listing_id: str
    source_name: SourceName
    source_url: str | None = None
    district: str | None = None
    area_total: float | None = None
    rooms: int | None = None
    floor: int | None = None
    condition: str | None = None
    listing_price: float | None = None
    adjusted_price: float
    similarity_score: float
    match_reason: str


class PredictResponse(BaseModel):
    valuation_method: str
    model_id: str | None = None
    model_name: str
    model_version: str
    feature_schema_version: str
    p10: float
    p50: float
    p90: float
    confidence_score: float
    factors: list[Factor]
    summary: str
    comparables: list[Comparable]
    data_source_summary: str


class ModelInfo(BaseModel):
    id: str
    display_name: str
    valuation_types: list[ValuationType]
    model_name: str
    model_version: str
    feature_schema_version: str
    description: str | None = None
    metrics: dict[str, object] = Field(default_factory=dict)
    is_default: bool = False


class ModelListResponse(BaseModel):
    models: list[ModelInfo]


PredictRequest.update_forward_refs()
