package domain

import "time"

type ValuationType string

const (
	ValuationTypeResidential ValuationType = "residential"
	ValuationTypeCommercial  ValuationType = "commercial"
)

type JobStatus string

const (
	JobStatusQueued     JobStatus = "queued"
	JobStatusProcessing JobStatus = "processing"
	JobStatusDone       JobStatus = "done"
	JobStatusFailed     JobStatus = "failed"
)

type MarketStatus string

const (
	MarketStatusBelow MarketStatus = "below_market"
	MarketStatusIn    MarketStatus = "in_market"
	MarketStatusAbove MarketStatus = "above_market"
)

type SourceName string

const (
	SourceNameManual  SourceName = "manual"
	SourceNameAvito   SourceName = "avito"
	SourceNameCian    SourceName = "cian"
	SourceNameBatch   SourceName = "batch"
	SourceNameSberAST SourceName = "sberbank_ast"
)

type ValuationMethod string

const (
	ValuationMethodComparablesEngine ValuationMethod = "comparables_engine_v1"
	ValuationMethodTransactionModel  ValuationMethod = "transaction_model_v1"
)

type Property struct {
	ID                  string        `json:"id,omitempty"`
	SourceName          SourceName    `json:"source_name,omitempty"`
	SourceURL           *string       `json:"source_url,omitempty"`
	ValuationType       ValuationType `json:"valuation_type,omitempty"`
	PropertyType        *string       `json:"property_type,omitempty"`
	CommercialSubtype   *string       `json:"commercial_subtype,omitempty"`
	Address             *string       `json:"address,omitempty"`
	District            *string       `json:"district,omitempty"`
	Latitude            *float64      `json:"latitude,omitempty"`
	Longitude           *float64      `json:"longitude,omitempty"`
	AreaTotal           *float64      `json:"area_total,omitempty"`
	AreaLiving          *float64      `json:"area_living,omitempty"`
	AreaKitchen         *float64      `json:"area_kitchen,omitempty"`
	Rooms               *int          `json:"rooms,omitempty"`
	Floor               *int          `json:"floor,omitempty"`
	FloorsTotal         *int          `json:"floors_total,omitempty"`
	YearBuilt           *int          `json:"year_built,omitempty"`
	Condition           *string       `json:"condition,omitempty"`
	HasBalcony          *bool         `json:"has_balcony,omitempty"`
	HasElevator         *bool         `json:"has_elevator,omitempty"`
	HasParking          *bool         `json:"has_parking,omitempty"`
	HasSeparateEntrance *bool         `json:"has_separate_entrance,omitempty"`
	LineType            *string       `json:"line_type,omitempty"`
	UsageType           *string       `json:"usage_type,omitempty"`
	ListingPrice        *float64      `json:"listing_price,omitempty"`
	CreatedAt           time.Time     `json:"created_at,omitempty"`
}

type MarketListing struct {
	ListingID         string        `json:"listing_id"`
	ValuationType     ValuationType `json:"valuation_type"`
	SourceName        SourceName    `json:"source_name"`
	SourceURL         *string       `json:"source_url,omitempty"`
	PropertyType      *string       `json:"property_type,omitempty"`
	CommercialSubtype *string       `json:"commercial_subtype,omitempty"`
	Address           *string       `json:"address,omitempty"`
	District          *string       `json:"district,omitempty"`
	Latitude          *float64      `json:"latitude,omitempty"`
	Longitude         *float64      `json:"longitude,omitempty"`
	AreaTotal         *float64      `json:"area_total,omitempty"`
	Rooms             *int          `json:"rooms,omitempty"`
	Floor             *int          `json:"floor,omitempty"`
	FloorsTotal       *int          `json:"floors_total,omitempty"`
	Condition         *string       `json:"condition,omitempty"`
	ListingPrice      *float64      `json:"listing_price,omitempty"`
	ObservedAt        time.Time     `json:"observed_at,omitempty"`
}

type Comparable struct {
	ListingID       string     `json:"listing_id"`
	SourceName      SourceName `json:"source_name"`
	SourceURL       *string    `json:"source_url,omitempty"`
	District        *string    `json:"district,omitempty"`
	AreaTotal       *float64   `json:"area_total,omitempty"`
	Rooms           *int       `json:"rooms,omitempty"`
	Floor           *int       `json:"floor,omitempty"`
	Condition       *string    `json:"condition,omitempty"`
	ListingPrice    *float64   `json:"listing_price,omitempty"`
	AdjustedPrice   float64    `json:"adjusted_price"`
	SimilarityScore float64    `json:"similarity_score"`
	MatchReason     string     `json:"match_reason"`
}

type Factor struct {
	Name        string  `json:"name"`
	Direction   string  `json:"direction"`
	Strength    float64 `json:"strength"`
	Description string  `json:"description"`
}

type PredictContext struct {
	Source    SourceName `json:"source"`
	JobID     *string    `json:"job_id,omitempty"`
	RequestID *string    `json:"request_id,omitempty"`
}

type PredictRequest struct {
	ContractVersion string          `json:"contract_version"`
	ModelID         string          `json:"model_id,omitempty"`
	ValuationType   ValuationType   `json:"valuation_type"`
	Property        Property        `json:"property"`
	Context         PredictContext  `json:"context"`
	CandidatePool   []MarketListing `json:"candidate_pool"`
}

type ModelInfo struct {
	ID                   string          `json:"id"`
	DisplayName          string          `json:"display_name"`
	ValuationTypes       []ValuationType `json:"valuation_types"`
	ModelName            string          `json:"model_name"`
	ModelVersion         string          `json:"model_version"`
	FeatureSchemaVersion string          `json:"feature_schema_version"`
	Description          string          `json:"description,omitempty"`
	Metrics              map[string]any  `json:"metrics,omitempty"`
	IsDefault            bool            `json:"is_default"`
}

type PredictResponse struct {
	ValuationMethod      ValuationMethod `json:"valuation_method"`
	ModelID              string          `json:"model_id,omitempty"`
	ModelName            string          `json:"model_name"`
	ModelVersion         string          `json:"model_version"`
	FeatureSchemaVersion string          `json:"feature_schema_version"`
	P10                  float64         `json:"p10"`
	P50                  float64         `json:"p50"`
	P90                  float64         `json:"p90"`
	ConfidenceScore      float64         `json:"confidence_score"`
	Factors              []Factor        `json:"factors"`
	Summary              string          `json:"summary"`
	Comparables          []Comparable    `json:"comparables"`
	DataSourceSummary    string          `json:"data_source_summary"`
}

type ValuationResult struct {
	ID                   string          `json:"valuation_id"`
	PropertyID           string          `json:"property_id"`
	ValuationType        ValuationType   `json:"valuation_type"`
	ValuationMethod      ValuationMethod `json:"valuation_method"`
	ModelID              string          `json:"model_id,omitempty"`
	ModelName            string          `json:"model_name"`
	ModelVersion         string          `json:"model_version"`
	FeatureSchemaVersion string          `json:"feature_schema_version"`
	P10                  float64         `json:"p10"`
	P50                  float64         `json:"p50"`
	P90                  float64         `json:"p90"`
	ConfidenceScore      float64         `json:"confidence_score"`
	MarketStatus         *MarketStatus   `json:"market_status,omitempty"`
	PriceDiffAbs         *float64        `json:"price_diff_abs,omitempty"`
	PriceDiffPct         *float64        `json:"price_diff_pct,omitempty"`
	Factors              []Factor        `json:"factors"`
	Summary              string          `json:"summary"`
	Comparables          []Comparable    `json:"comparables"`
	DataSourceSummary    string          `json:"data_source_summary"`
	CreatedAt            time.Time       `json:"created_at"`
}

type Job struct {
	ID                 string     `json:"job_id"`
	SourceName         SourceName `json:"source_name"`
	SourceURL          string     `json:"source_url"`
	ModelID            string     `json:"model_id,omitempty"`
	Status             JobStatus  `json:"status"`
	ValuationID        *string    `json:"valuation_id,omitempty"`
	ResultValuationIDs []string   `json:"result_valuation_ids,omitempty"`
	ItemsTotal         int        `json:"items_total"`
	ItemsProcessed     int        `json:"items_processed"`
	ItemsSucceeded     int        `json:"items_succeeded"`
	ItemsFailed        int        `json:"items_failed"`
	ErrorMessage       *string    `json:"error_message,omitempty"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}
