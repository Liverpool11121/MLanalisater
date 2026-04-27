package domain

import "testing"

func TestComputeMarketStatus(t *testing.T) {
	price := 90.0
	if status := ComputeMarketStatus(&price, 100, 120); status == nil || *status != MarketStatusBelow {
		t.Fatalf("expected below_market, got %#v", status)
	}

	price = 130.0
	if status := ComputeMarketStatus(&price, 100, 120); status == nil || *status != MarketStatusAbove {
		t.Fatalf("expected above_market, got %#v", status)
	}

	price = 115.0
	if status := ComputeMarketStatus(&price, 100, 120); status == nil || *status != MarketStatusIn {
		t.Fatalf("expected in_market, got %#v", status)
	}
}

func TestValidatePropertyForValuationResidential(t *testing.T) {
	propertyType := "apartment"
	district := "Primorsky"
	areaTotal := 42.0

	property := Property{
		PropertyType: &propertyType,
		District:     &district,
		AreaTotal:    &areaTotal,
	}

	if err := ValidatePropertyForValuation(ValuationTypeResidential, property); err != nil {
		t.Fatalf("expected property to be valid, got error %v", err)
	}
}

func TestValidatePropertyForValuationCommercialRequiresSubtypeOrType(t *testing.T) {
	district := "Central"
	areaTotal := 65.0

	property := Property{
		District:  &district,
		AreaTotal: &areaTotal,
	}

	if err := ValidatePropertyForValuation(ValuationTypeCommercial, property); err == nil {
		t.Fatal("expected validation error")
	}
}

