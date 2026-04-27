package cian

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

	property, err := parser.Parse(context.Background(), server.URL+"/www.cian.ru/residential")
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	if property.ValuationType != "residential" {
		t.Fatalf("expected residential valuation type, got %s", property.ValuationType)
	}
	if property.PropertyType == nil || *property.PropertyType != "studio" {
		t.Fatalf("unexpected property_type: %#v", property.PropertyType)
	}
	if property.District == nil || *property.District != "Moskovsky" {
		t.Fatalf("unexpected district: %#v", property.District)
	}
	if property.AreaTotal == nil || *property.AreaTotal != 31 {
		t.Fatalf("unexpected area_total: %#v", property.AreaTotal)
	}
}

func TestParseCommercialFixture(t *testing.T) {
	parser := NewParser()
	server := fixtureServer(t, "commercial_listing.html")
	defer server.Close()

	property, err := parser.Parse(context.Background(), server.URL+"/www.cian.ru/commercial")
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	if property.ValuationType != "commercial" {
		t.Fatalf("expected commercial valuation type, got %s", property.ValuationType)
	}
	if property.PropertyType == nil || *property.PropertyType != "commercial_unit" {
		t.Fatalf("unexpected property_type: %#v", property.PropertyType)
	}
	if property.CommercialSubtype == nil || *property.CommercialSubtype != "office" {
		t.Fatalf("unexpected commercial_subtype: %#v", property.CommercialSubtype)
	}
	if property.ListingPrice == nil || *property.ListingPrice != 16500000 {
		t.Fatalf("unexpected listing_price: %#v", property.ListingPrice)
	}
}

func TestParseResidentialTextFallback(t *testing.T) {
	parser := NewParser()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write([]byte(`
			<html>
			  <head><title>Продается 2-комн. квартира, 51,94 м²</title></head>
			  <body>
			    Санкт-Петербург, Центральный район
			    Общая площадь 51,94 м²
			    Этаж 4 из 7
			    Чистовая отделка
			    19 300 000 ₽
			  </body>
			</html>`))
	}))
	defer server.Close()

	property, err := parser.Parse(context.Background(), server.URL+"/sale/flat/327096246/")
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	if property.ValuationType != "residential" {
		t.Fatalf("expected residential valuation type, got %s", property.ValuationType)
	}
	if property.District == nil || *property.District != "Центральный" {
		t.Fatalf("unexpected district: %#v", property.District)
	}
	if property.AreaTotal == nil || *property.AreaTotal != 51.94 {
		t.Fatalf("unexpected area_total: %#v", property.AreaTotal)
	}
	if property.ListingPrice == nil || *property.ListingPrice != 19300000 {
		t.Fatalf("unexpected listing_price: %#v", property.ListingPrice)
	}
}

func fixtureServer(t *testing.T, fixtureName string) *httptest.Server {
	t.Helper()

	fixturePath := filepath.Join("..", "..", "..", "..", "testdata", "parsers", "cian", fixtureName)
	payload, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write(payload)
	}))
}
