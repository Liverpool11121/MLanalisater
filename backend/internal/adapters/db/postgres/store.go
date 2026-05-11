package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mlanalisator/backend/internal/domain"
)

type Store struct {
	client *Client
}

func NewStore(dsn string) (*Store, error) {
	client, err := NewClient(dsn)
	if err != nil {
		return nil, err
	}

	return &Store{client: client}, nil
}

func (s *Store) Ping(ctx context.Context) error {
	return s.client.Ping(ctx)
}

func (s *Store) SaveProperty(ctx context.Context, property domain.Property) error {
	query := fmt.Sprintf(`
INSERT INTO properties (
    id, source_name, source_url, valuation_type, property_type, commercial_subtype,
    address, district, latitude, longitude, area_total, area_living, area_kitchen,
    rooms, floor, floors_total, year_built, condition, has_balcony, has_elevator,
    has_parking, has_separate_entrance, line_type, usage_type, listing_price, created_at
) VALUES (
    %s, %s, %s, %s, %s, %s,
    %s, %s, %s, %s, %s, %s, %s,
    %s, %s, %s, %s, %s, %s, %s,
    %s, %s, %s, %s, %s, %s
)
ON CONFLICT (id) DO UPDATE SET
    source_name = EXCLUDED.source_name,
    source_url = EXCLUDED.source_url,
    valuation_type = EXCLUDED.valuation_type,
    property_type = EXCLUDED.property_type,
    commercial_subtype = EXCLUDED.commercial_subtype,
    address = EXCLUDED.address,
    district = EXCLUDED.district,
    latitude = EXCLUDED.latitude,
    longitude = EXCLUDED.longitude,
    area_total = EXCLUDED.area_total,
    area_living = EXCLUDED.area_living,
    area_kitchen = EXCLUDED.area_kitchen,
    rooms = EXCLUDED.rooms,
    floor = EXCLUDED.floor,
    floors_total = EXCLUDED.floors_total,
    year_built = EXCLUDED.year_built,
    condition = EXCLUDED.condition,
    has_balcony = EXCLUDED.has_balcony,
    has_elevator = EXCLUDED.has_elevator,
    has_parking = EXCLUDED.has_parking,
    has_separate_entrance = EXCLUDED.has_separate_entrance,
    line_type = EXCLUDED.line_type,
    usage_type = EXCLUDED.usage_type,
    listing_price = EXCLUDED.listing_price,
    created_at = EXCLUDED.created_at
`,
		sqlString(property.ID),
		sqlString(string(property.SourceName)),
		sqlNullableString(property.SourceURL),
		sqlString(string(property.ValuationType)),
		sqlNullableString(property.PropertyType),
		sqlNullableString(property.CommercialSubtype),
		sqlNullableString(property.Address),
		sqlNullableString(property.District),
		sqlNullableFloat64(property.Latitude),
		sqlNullableFloat64(property.Longitude),
		sqlNullableFloat64(property.AreaTotal),
		sqlNullableFloat64(property.AreaLiving),
		sqlNullableFloat64(property.AreaKitchen),
		sqlNullableInt(property.Rooms),
		sqlNullableInt(property.Floor),
		sqlNullableInt(property.FloorsTotal),
		sqlNullableInt(property.YearBuilt),
		sqlNullableString(property.Condition),
		sqlNullableBool(property.HasBalcony),
		sqlNullableBool(property.HasElevator),
		sqlNullableBool(property.HasParking),
		sqlNullableBool(property.HasSeparateEntrance),
		sqlNullableString(property.LineType),
		sqlNullableString(property.UsageType),
		sqlNullableFloat64(property.ListingPrice),
		sqlTime(property.CreatedAt),
	)

	return s.client.Exec(ctx, query)
}

func (s *Store) GetProperty(ctx context.Context, id string) (domain.Property, error) {
	query := coalesceJSONTextQuery(fmt.Sprintf(`
SELECT row_to_json(t)::text
FROM (
    SELECT
        id,
        source_name,
        source_url,
        valuation_type,
        property_type,
        commercial_subtype,
        address,
        district,
        latitude,
        longitude,
        area_total,
        area_living,
        area_kitchen,
        rooms,
        floor,
        floors_total,
        year_built,
        condition,
        has_balcony,
        has_elevator,
        has_parking,
        has_separate_entrance,
        line_type,
        usage_type,
        listing_price,
        created_at
    FROM properties
    WHERE id = %s
) t`, sqlString(id)))

	payload, err := s.client.QuerySingleString(ctx, query)
	if err != nil {
		return domain.Property{}, err
	}
	if payload == "" {
		return domain.Property{}, fmt.Errorf("%w: property", domain.ErrNotFound)
	}

	var property domain.Property
	if err := json.Unmarshal([]byte(payload), &property); err != nil {
		return domain.Property{}, err
	}

	return property, nil
}

func (s *Store) SaveValuation(ctx context.Context, valuation domain.ValuationResult) error {
	factorsJSON, err := sqlJSON(valuation.Factors)
	if err != nil {
		return err
	}
	comparablesJSON, err := sqlJSON(valuation.Comparables)
	if err != nil {
		return err
	}

	query := fmt.Sprintf(`
INSERT INTO valuation_results (
    id, property_id, valuation_type, model_id, model_name, model_version, feature_schema_version,
    p10, p50, p90, confidence_score, market_status, price_diff_abs, price_diff_pct,
    factors_json, summary, valuation_method, comparables_json, data_source_summary, created_at
) VALUES (
    %s, %s, %s, %s, %s, %s, %s,
    %f, %f, %f, %f, %s, %s, %s,
    %s, %s, %s, %s, %s, %s
)
ON CONFLICT (id) DO UPDATE SET
    property_id = EXCLUDED.property_id,
    valuation_type = EXCLUDED.valuation_type,
    model_id = EXCLUDED.model_id,
    model_name = EXCLUDED.model_name,
    model_version = EXCLUDED.model_version,
    feature_schema_version = EXCLUDED.feature_schema_version,
    p10 = EXCLUDED.p10,
    p50 = EXCLUDED.p50,
    p90 = EXCLUDED.p90,
    confidence_score = EXCLUDED.confidence_score,
    market_status = EXCLUDED.market_status,
    price_diff_abs = EXCLUDED.price_diff_abs,
    price_diff_pct = EXCLUDED.price_diff_pct,
    factors_json = EXCLUDED.factors_json,
    summary = EXCLUDED.summary,
    valuation_method = EXCLUDED.valuation_method,
    comparables_json = EXCLUDED.comparables_json,
    data_source_summary = EXCLUDED.data_source_summary,
    created_at = EXCLUDED.created_at
`,
		sqlString(valuation.ID),
		sqlString(valuation.PropertyID),
		sqlString(string(valuation.ValuationType)),
		sqlString(valuation.ModelID),
		sqlString(valuation.ModelName),
		sqlString(valuation.ModelVersion),
		sqlString(valuation.FeatureSchemaVersion),
		valuation.P10,
		valuation.P50,
		valuation.P90,
		valuation.ConfidenceScore,
		sqlNullableMarketStatus(valuation.MarketStatus),
		sqlNullableFloat64(valuation.PriceDiffAbs),
		sqlNullableFloat64(valuation.PriceDiffPct),
		factorsJSON,
		sqlString(valuation.Summary),
		sqlString(string(valuation.ValuationMethod)),
		comparablesJSON,
		sqlString(valuation.DataSourceSummary),
		sqlTime(valuation.CreatedAt),
	)

	return s.client.Exec(ctx, query)
}

func (s *Store) GetValuation(ctx context.Context, id string) (domain.ValuationResult, error) {
	query := coalesceJSONTextQuery(fmt.Sprintf(`
SELECT row_to_json(t)::text
FROM (
    SELECT
        id AS valuation_id,
        property_id,
        valuation_type,
        valuation_method,
        model_id,
        model_name,
        model_version,
        feature_schema_version,
        p10,
        p50,
        p90,
        confidence_score,
        market_status,
        price_diff_abs,
        price_diff_pct,
        factors_json AS factors,
        summary,
        comparables_json AS comparables,
        data_source_summary,
        created_at
    FROM valuation_results
    WHERE id = %s
) t`, sqlString(id)))

	payload, err := s.client.QuerySingleString(ctx, query)
	if err != nil {
		return domain.ValuationResult{}, err
	}
	if payload == "" {
		return domain.ValuationResult{}, fmt.Errorf("%w: valuation", domain.ErrNotFound)
	}

	var valuation domain.ValuationResult
	if err := json.Unmarshal([]byte(payload), &valuation); err != nil {
		return domain.ValuationResult{}, err
	}

	return valuation, nil
}

func (s *Store) SaveJob(ctx context.Context, job domain.Job) error {
	query := buildUpsertJobQuery(job)
	return s.client.Exec(ctx, query)
}

func (s *Store) UpdateJob(ctx context.Context, job domain.Job) error {
	query := buildUpsertJobQuery(job)
	return s.client.Exec(ctx, query)
}

func (s *Store) GetJob(ctx context.Context, id string) (domain.Job, error) {
	query := coalesceJSONTextQuery(fmt.Sprintf(`
SELECT row_to_json(t)::text
FROM (
    SELECT
        id AS job_id,
        source_name,
        source_url,
        model_id,
        status,
        valuation_id,
        result_valuation_ids_json AS result_valuation_ids,
        items_total,
        items_processed,
        items_succeeded,
        items_failed,
        error_message,
        created_at,
        updated_at
    FROM jobs
    WHERE id = %s
) t`, sqlString(id)))

	payload, err := s.client.QuerySingleString(ctx, query)
	if err != nil {
		return domain.Job{}, err
	}
	if payload == "" {
		return domain.Job{}, fmt.Errorf("%w: job", domain.ErrNotFound)
	}

	var job domain.Job
	if err := json.Unmarshal([]byte(payload), &job); err != nil {
		return domain.Job{}, err
	}

	return job, nil
}

func (s *Store) ListJobsByStatus(ctx context.Context, status domain.JobStatus, limit int) ([]domain.Job, error) {
	if limit <= 0 {
		limit = 50
	}

	query := coalesceJSONTextQuery(fmt.Sprintf(`
SELECT json_agg(row_to_json(t) ORDER BY t.created_at)::text
FROM (
    SELECT
        id AS job_id,
        source_name,
        source_url,
        model_id,
        status,
        valuation_id,
        result_valuation_ids_json AS result_valuation_ids,
        items_total,
        items_processed,
        items_succeeded,
        items_failed,
        error_message,
        created_at,
        updated_at
    FROM jobs
    WHERE status = %s
    ORDER BY created_at
    LIMIT %d
) t`, sqlString(string(status)), limit))

	payload, err := s.client.QuerySingleString(ctx, query)
	if err != nil {
		return nil, err
	}
	if payload == "" {
		return []domain.Job{}, nil
	}

	var jobs []domain.Job
	if err := json.Unmarshal([]byte(payload), &jobs); err != nil {
		return nil, err
	}

	return jobs, nil
}

func (s *Store) UpsertMarketListings(ctx context.Context, listings []domain.MarketListing) error {
	for _, listing := range listings {
		query := fmt.Sprintf(`
INSERT INTO market_listings (
    listing_id, valuation_type, source_name, source_url, property_type, commercial_subtype,
    address, district, latitude, longitude, area_total, rooms, floor, floors_total,
    condition, listing_price, observed_at
) VALUES (
    %s, %s, %s, %s, %s, %s,
    %s, %s, %s, %s, %s, %s, %s, %s,
    %s, %s, %s
)
ON CONFLICT (listing_id) DO UPDATE SET
    valuation_type = EXCLUDED.valuation_type,
    source_name = EXCLUDED.source_name,
    source_url = EXCLUDED.source_url,
    property_type = EXCLUDED.property_type,
    commercial_subtype = EXCLUDED.commercial_subtype,
    address = EXCLUDED.address,
    district = EXCLUDED.district,
    latitude = EXCLUDED.latitude,
    longitude = EXCLUDED.longitude,
    area_total = EXCLUDED.area_total,
    rooms = EXCLUDED.rooms,
    floor = EXCLUDED.floor,
    floors_total = EXCLUDED.floors_total,
    condition = EXCLUDED.condition,
    listing_price = EXCLUDED.listing_price,
    observed_at = EXCLUDED.observed_at
`,
			sqlString(listing.ListingID),
			sqlString(string(listing.ValuationType)),
			sqlString(string(listing.SourceName)),
			sqlNullableString(listing.SourceURL),
			sqlNullableString(listing.PropertyType),
			sqlNullableString(listing.CommercialSubtype),
			sqlNullableString(listing.Address),
			sqlNullableString(listing.District),
			sqlNullableFloat64(listing.Latitude),
			sqlNullableFloat64(listing.Longitude),
			sqlNullableFloat64(listing.AreaTotal),
			sqlNullableInt(listing.Rooms),
			sqlNullableInt(listing.Floor),
			sqlNullableInt(listing.FloorsTotal),
			sqlNullableString(listing.Condition),
			sqlNullableFloat64(listing.ListingPrice),
			sqlTime(listing.ObservedAt),
		)

		if err := s.client.Exec(ctx, query); err != nil {
			return err
		}
	}

	return nil
}

func (s *Store) FindCandidatePool(
	ctx context.Context,
	valuationType domain.ValuationType,
	property domain.Property,
	limit int,
) ([]domain.MarketListing, error) {
	if limit <= 0 {
		limit = 20
	}

	conditions := []string{
		fmt.Sprintf("valuation_type = %s", sqlString(string(valuationType))),
		"listing_price IS NOT NULL",
	}
	orderBy := []string{
		fmt.Sprintf("CASE WHEN district = %s THEN 0 ELSE 1 END", sqlNullableString(property.District)),
	}

	if valuationType == domain.ValuationTypeResidential && property.PropertyType != nil {
		conditions = append(conditions, fmt.Sprintf("(property_type = %s OR property_type IS NULL)", sqlNullableString(property.PropertyType)))
	}
	if valuationType == domain.ValuationTypeCommercial && property.CommercialSubtype != nil {
		conditions = append(conditions, fmt.Sprintf("(commercial_subtype = %s OR commercial_subtype IS NULL)", sqlNullableString(property.CommercialSubtype)))
	}
	if property.AreaTotal != nil {
		orderBy = append(orderBy, fmt.Sprintf("ABS(COALESCE(area_total, %f) - %f)", *property.AreaTotal, *property.AreaTotal))
	}
	if property.Rooms != nil {
		orderBy = append(orderBy, fmt.Sprintf("ABS(COALESCE(rooms, %d) - %d)", *property.Rooms, *property.Rooms))
	}
	if property.Floor != nil {
		orderBy = append(orderBy, fmt.Sprintf("ABS(COALESCE(floor, %d) - %d)", *property.Floor, *property.Floor))
	}
	orderBy = append(orderBy, "observed_at DESC")

	query := coalesceJSONTextQuery(fmt.Sprintf(`
SELECT json_agg(row_to_json(t))::text
FROM (
    SELECT
        listing_id,
        valuation_type,
        source_name,
        source_url,
        property_type,
        commercial_subtype,
        address,
        district,
        latitude,
        longitude,
        area_total,
        rooms,
        floor,
        floors_total,
        condition,
        listing_price,
        observed_at
    FROM market_listings
    WHERE %s
    ORDER BY %s
    LIMIT %d
) t`, strings.Join(conditions, " AND "), strings.Join(orderBy, ", "), limit))

	payload, err := s.client.QuerySingleString(ctx, query)
	if err != nil {
		return nil, err
	}
	if payload == "" {
		return []domain.MarketListing{}, nil
	}

	var listings []domain.MarketListing
	if err := json.Unmarshal([]byte(payload), &listings); err != nil {
		return nil, err
	}

	return listings, nil
}

func buildUpsertJobQuery(job domain.Job) string {
	resultIDsJSON := "'[]'::jsonb"
	if encoded, err := sqlJSON(job.ResultValuationIDs); err == nil {
		resultIDsJSON = encoded
	}

	return fmt.Sprintf(`
INSERT INTO jobs (
    id, source_name, source_url, model_id, status, valuation_id, result_valuation_ids_json,
    items_total, items_processed, items_succeeded, items_failed,
    error_message, created_at, updated_at
) VALUES (
    %s, %s, %s, %s, %s, %s, %s,
    %d, %d, %d, %d,
    %s, %s, %s
)
ON CONFLICT (id) DO UPDATE SET
    source_name = EXCLUDED.source_name,
    source_url = EXCLUDED.source_url,
    model_id = EXCLUDED.model_id,
    status = EXCLUDED.status,
    valuation_id = EXCLUDED.valuation_id,
    result_valuation_ids_json = EXCLUDED.result_valuation_ids_json,
    items_total = EXCLUDED.items_total,
    items_processed = EXCLUDED.items_processed,
    items_succeeded = EXCLUDED.items_succeeded,
    items_failed = EXCLUDED.items_failed,
    error_message = EXCLUDED.error_message,
    created_at = EXCLUDED.created_at,
    updated_at = EXCLUDED.updated_at
`,
		sqlString(job.ID),
		sqlString(string(job.SourceName)),
		sqlString(job.SourceURL),
		sqlString(job.ModelID),
		sqlString(string(job.Status)),
		sqlNullableString(job.ValuationID),
		resultIDsJSON,
		job.ItemsTotal,
		job.ItemsProcessed,
		job.ItemsSucceeded,
		job.ItemsFailed,
		sqlNullableString(job.ErrorMessage),
		sqlTime(job.CreatedAt),
		sqlTime(job.UpdatedAt),
	)
}

func sqlNullableMarketStatus(value *domain.MarketStatus) string {
	if value == nil {
		return "NULL"
	}
	return sqlString(string(*value))
}
