package domain

import (
	"errors"
	"fmt"
)

var (
	ErrValidation = errors.New("validation error")
	ErrNotFound   = errors.New("not found")
)

func ValidatePropertyForValuation(valuationType ValuationType, property Property) error {
	if property.AreaTotal == nil || *property.AreaTotal <= 0 {
		return fmt.Errorf("%w: area_total is required and must be positive", ErrValidation)
	}

	hasLocation := property.District != nil ||
		property.Address != nil ||
		(property.Latitude != nil && property.Longitude != nil)
	if !hasLocation {
		return fmt.Errorf("%w: district, address or latitude/longitude is required", ErrValidation)
	}

	switch valuationType {
	case ValuationTypeResidential:
		if property.PropertyType == nil || *property.PropertyType == "" {
			return fmt.Errorf("%w: property_type is required for residential valuation", ErrValidation)
		}
	case ValuationTypeCommercial:
		if (property.PropertyType == nil || *property.PropertyType == "") &&
			(property.CommercialSubtype == nil || *property.CommercialSubtype == "") {
			return fmt.Errorf("%w: property_type or commercial_subtype is required for commercial valuation", ErrValidation)
		}
	default:
		return fmt.Errorf("%w: unsupported valuation_type", ErrValidation)
	}

	return nil
}

func ComputeMarketStatus(listingPrice *float64, p10, p90 float64) *MarketStatus {
	if listingPrice == nil {
		return nil
	}

	status := MarketStatusIn
	if *listingPrice < p10 {
		status = MarketStatusBelow
	}
	if *listingPrice > p90 {
		status = MarketStatusAbove
	}

	return &status
}

func ComputePriceDiffs(listingPrice *float64, p50 float64) (*float64, *float64) {
	if listingPrice == nil {
		return nil, nil
	}

	abs := *listingPrice - p50
	pct := 0.0
	if p50 != 0 {
		pct = abs / p50 * 100
	}

	return &abs, &pct
}
