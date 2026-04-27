CREATE TYPE valuation_type AS ENUM ('residential', 'commercial');
CREATE TYPE job_status AS ENUM ('queued', 'processing', 'done', 'failed');
CREATE TYPE market_status AS ENUM ('below_market', 'in_market', 'above_market');
CREATE TYPE source_name AS ENUM ('manual', 'avito', 'cian', 'batch');

CREATE TABLE properties (
    id TEXT PRIMARY KEY,
    source_name source_name NOT NULL,
    source_url TEXT,
    valuation_type valuation_type NOT NULL,
    property_type TEXT,
    commercial_subtype TEXT,
    address TEXT,
    district TEXT,
    latitude DOUBLE PRECISION,
    longitude DOUBLE PRECISION,
    area_total DOUBLE PRECISION,
    area_living DOUBLE PRECISION,
    area_kitchen DOUBLE PRECISION,
    rooms INTEGER,
    floor INTEGER,
    floors_total INTEGER,
    year_built INTEGER,
    condition TEXT,
    has_balcony BOOLEAN,
    has_elevator BOOLEAN,
    has_parking BOOLEAN,
    has_separate_entrance BOOLEAN,
    line_type TEXT,
    usage_type TEXT,
    listing_price DOUBLE PRECISION,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE model_versions (
    id TEXT PRIMARY KEY,
    model_name TEXT NOT NULL,
    valuation_type valuation_type NOT NULL,
    model_version TEXT NOT NULL,
    feature_schema_version TEXT NOT NULL,
    metrics_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    artifact_path TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE valuation_results (
    id TEXT PRIMARY KEY,
    property_id TEXT NOT NULL REFERENCES properties(id),
    valuation_type valuation_type NOT NULL,
    model_name TEXT NOT NULL,
    model_version TEXT NOT NULL,
    feature_schema_version TEXT NOT NULL,
    p10 DOUBLE PRECISION NOT NULL,
    p50 DOUBLE PRECISION NOT NULL,
    p90 DOUBLE PRECISION NOT NULL,
    confidence_score DOUBLE PRECISION NOT NULL,
    market_status market_status,
    price_diff_abs DOUBLE PRECISION,
    price_diff_pct DOUBLE PRECISION,
    factors_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    summary TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE jobs (
    id TEXT PRIMARY KEY,
    source_name source_name NOT NULL,
    source_url TEXT NOT NULL,
    status job_status NOT NULL,
    valuation_id TEXT REFERENCES valuation_results(id),
    error_message TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE listing_cache (
    id TEXT PRIMARY KEY,
    source_name source_name NOT NULL,
    source_url TEXT NOT NULL,
    title TEXT,
    listing_price DOUBLE PRECISION,
    extracted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    short_text TEXT,
    extracted_payload_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    image_urls_json JSONB NOT NULL DEFAULT '[]'::jsonb
);

CREATE INDEX idx_properties_valuation_type ON properties(valuation_type);
CREATE INDEX idx_valuation_results_property_id ON valuation_results(property_id);
CREATE INDEX idx_jobs_status ON jobs(status);
CREATE INDEX idx_listing_cache_source_name ON listing_cache(source_name);

