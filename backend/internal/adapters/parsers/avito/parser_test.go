package avito

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestParseResidentialFixture(t *testing.T) {
	parser := NewParser()
	server := fixtureServer(t, "residential_listing.html")
	defer server.Close()

	property, err := parser.Parse(context.Background(), server.URL+"/www.avito.ru/residential")
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	if property.ValuationType != "residential" {
		t.Fatalf("expected residential valuation type, got %s", property.ValuationType)
	}
	if property.PropertyType == nil || *property.PropertyType != "apartment" {
		t.Fatalf("unexpected property_type: %#v", property.PropertyType)
	}
	if property.District == nil || *property.District != "Primorsky" {
		t.Fatalf("unexpected district: %#v", property.District)
	}
	if property.AreaTotal == nil || *property.AreaTotal != 42.5 {
		t.Fatalf("unexpected area_total: %#v", property.AreaTotal)
	}
	if property.Rooms == nil || *property.Rooms != 2 {
		t.Fatalf("unexpected rooms: %#v", property.Rooms)
	}
}

func TestParseCommercialFixture(t *testing.T) {
	parser := NewParser()
	server := fixtureServer(t, "commercial_listing.html")
	defer server.Close()

	property, err := parser.Parse(context.Background(), server.URL+"/www.avito.ru/commercial")
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	if property.ValuationType != "commercial" {
		t.Fatalf("expected commercial valuation type, got %s", property.ValuationType)
	}
	if property.PropertyType == nil || *property.PropertyType != "commercial_unit" {
		t.Fatalf("unexpected property_type: %#v", property.PropertyType)
	}
	if property.CommercialSubtype == nil || *property.CommercialSubtype != "retail" {
		t.Fatalf("unexpected commercial_subtype: %#v", property.CommercialSubtype)
	}
	if property.ListingPrice == nil || *property.ListingPrice != 12900000 {
		t.Fatalf("unexpected listing_price: %#v", property.ListingPrice)
	}
}

func fixtureServer(t *testing.T, fixtureName string) *httptest.Server {
	t.Helper()

	fixturePath := filepath.Join("..", "..", "..", "..", "testdata", "parsers", "avito", fixtureName)
	payload, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write(payload)
	}))
}
