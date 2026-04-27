package bootstrap

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mlanalisator/backend/internal/domain"
	"github.com/mlanalisator/backend/internal/ports"
)

func ImportSeedDataset(
	ctx context.Context,
	repo ports.MarketListingRepository,
	path string,
) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return err
	}

	indexes := map[string]int{}
	for idx, value := range header {
		indexes[strings.TrimSpace(strings.ToLower(value))] = idx
	}

	required := []string{
		"listing_id", "valuation_type", "source_name", "listing_price", "observed_at",
	}
	for _, field := range required {
		if _, ok := indexes[field]; !ok {
			return fmt.Errorf("seed dataset is missing required column %q", field)
		}
	}

	listings := make([]domain.MarketListing, 0)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if len(record) == 0 {
			continue
		}

		listing, err := parseListingRecord(indexes, record)
		if err != nil {
			return err
		}
		listings = append(listings, listing)
	}

	return repo.UpsertMarketListings(ctx, listings)
}

func parseListingRecord(indexes map[string]int, record []string) (domain.MarketListing, error) {
	get := func(name string) string {
		idx, ok := indexes[name]
		if !ok || idx >= len(record) {
			return ""
		}
		return strings.TrimSpace(record[idx])
	}

	valuationType := domain.ValuationType(get("valuation_type"))
	sourceName := domain.SourceName(get("source_name"))
	listingPrice, err := parseRequiredFloat(get("listing_price"))
	if err != nil {
		return domain.MarketListing{}, fmt.Errorf("listing_price: %w", err)
	}
	observedAt, err := time.Parse(time.RFC3339, get("observed_at"))
	if err != nil {
		return domain.MarketListing{}, fmt.Errorf("observed_at: %w", err)
	}

	return domain.MarketListing{
		ListingID:         get("listing_id"),
		ValuationType:     valuationType,
		SourceName:        sourceName,
		SourceURL:         parseOptionalString(get("source_url")),
		PropertyType:      parseOptionalString(get("property_type")),
		CommercialSubtype: parseOptionalString(get("commercial_subtype")),
		Address:           parseOptionalString(get("address")),
		District:          parseOptionalString(get("district")),
		Latitude:          parseOptionalFloat(get("latitude")),
		Longitude:         parseOptionalFloat(get("longitude")),
		AreaTotal:         parseOptionalFloat(get("area_total")),
		Rooms:             parseOptionalInt(get("rooms")),
		Floor:             parseOptionalInt(get("floor")),
		FloorsTotal:       parseOptionalInt(get("floors_total")),
		Condition:         parseOptionalString(get("condition")),
		ListingPrice:      &listingPrice,
		ObservedAt:        observedAt.UTC(),
	}, nil
}

func parseRequiredFloat(value string) (float64, error) {
	parsed := strings.ReplaceAll(strings.TrimSpace(value), ",", ".")
	return strconv.ParseFloat(parsed, 64)
}

func parseOptionalFloat(value string) *float64 {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	parsed, err := strconv.ParseFloat(strings.ReplaceAll(trimmed, ",", "."), 64)
	if err != nil {
		return nil
	}
	return &parsed
}

func parseOptionalInt(value string) *int {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil {
		return nil
	}
	return &parsed
}

func parseOptionalString(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
