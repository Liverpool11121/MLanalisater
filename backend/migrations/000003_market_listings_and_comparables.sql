CREATE TABLE IF NOT EXISTS market_listings (
    listing_id TEXT PRIMARY KEY,
    valuation_type valuation_type NOT NULL,
    source_name source_name NOT NULL,
    source_url TEXT,
    property_type TEXT,
    commercial_subtype TEXT,
    address TEXT,
    district TEXT,
    latitude DOUBLE PRECISION,
    longitude DOUBLE PRECISION,
    area_total DOUBLE PRECISION,
    rooms INTEGER,
    floor INTEGER,
    floors_total INTEGER,
    condition TEXT,
    listing_price DOUBLE PRECISION NOT NULL,
    observed_at TIMESTAMPTZ NOT NULL
);

ALTER TABLE valuation_results
    ADD COLUMN IF NOT EXISTS valuation_method TEXT NOT NULL DEFAULT 'comparables_engine_v1',
    ADD COLUMN IF NOT EXISTS comparables_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS data_source_summary TEXT NOT NULL DEFAULT '';

CREATE INDEX IF NOT EXISTS idx_market_listings_valuation_type ON market_listings(valuation_type);
CREATE INDEX IF NOT EXISTS idx_market_listings_district ON market_listings(district);
CREATE INDEX IF NOT EXISTS idx_market_listings_property_type ON market_listings(property_type);
CREATE INDEX IF NOT EXISTS idx_market_listings_commercial_subtype ON market_listings(commercial_subtype);
