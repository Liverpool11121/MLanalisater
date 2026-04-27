-- name: CreateProperty :one
INSERT INTO properties (
    id, source_name, source_url, valuation_type, property_type, commercial_subtype,
    address, district, latitude, longitude, area_total, area_living, area_kitchen,
    rooms, floor, floors_total, year_built, condition, has_balcony, has_elevator,
    has_parking, has_separate_entrance, line_type, usage_type, listing_price, created_at
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11, $12, $13,
    $14, $15, $16, $17, $18, $19, $20,
    $21, $22, $23, $24, $25, $26
)
RETURNING *;

-- name: GetProperty :one
SELECT * FROM properties WHERE id = $1;

-- name: CreateValuationResult :one
INSERT INTO valuation_results (
    id, property_id, valuation_type, model_name, model_version, feature_schema_version,
    p10, p50, p90, confidence_score, market_status, price_diff_abs, price_diff_pct,
    factors_json, summary, created_at
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11, $12, $13,
    $14, $15, $16
)
RETURNING *;

-- name: GetValuationResult :one
SELECT * FROM valuation_results WHERE id = $1;

-- name: CreateJob :one
INSERT INTO jobs (id, source_name, source_url, status, valuation_id, error_message, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: UpdateJob :one
UPDATE jobs
SET status = $2, valuation_id = $3, error_message = $4, updated_at = $5
WHERE id = $1
RETURNING *;

-- name: GetJob :one
SELECT * FROM jobs WHERE id = $1;
