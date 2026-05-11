package sberbankast

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSupportsSberbankASTHosts(t *testing.T) {
	parser := NewParser()
	if !parser.Supports("https://utp.sberbank-ast.ru/AP/NBT/PurchaseView/9/0/0/2698093") {
		t.Fatal("expected utp.sberbank-ast.ru to be supported")
	}
	if !parser.Supports("https://www.avito.ru/spb/kvartiry/1") {
		return
	}
	t.Fatal("did not expect avito host to be supported")
}

func TestParseResidentialFixture(t *testing.T) {
	parser := NewParser()
	server := fixtureServer(t, "residential_lot.html")
	defer server.Close()

	property, err := parser.Parse(context.Background(), server.URL+"/AP/NBT/PurchaseView/9/0/0/1")
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	if property.ValuationType != "residential" {
		t.Fatalf("expected residential valuation type, got %s", property.ValuationType)
	}
	if property.AreaTotal == nil || *property.AreaTotal != 51.7 {
		t.Fatalf("unexpected area_total: %#v", property.AreaTotal)
	}
	if property.ListingPrice == nil || *property.ListingPrice != 6543542.99 {
		t.Fatalf("unexpected listing_price: %#v", property.ListingPrice)
	}
}

func TestParseCommercialFixture(t *testing.T) {
	parser := NewParser()
	server := fixtureServer(t, "commercial_lot.html")
	defer server.Close()

	property, err := parser.Parse(context.Background(), server.URL+"/AP/NBT/PurchaseView/9/0/0/2")
	if err != nil {
		t.Fatalf("Parse returned error: %v", err)
	}

	if property.ValuationType != "commercial" {
		t.Fatalf("expected commercial valuation type, got %s", property.ValuationType)
	}
	if property.CommercialSubtype == nil || *property.CommercialSubtype != "free_use" {
		t.Fatalf("unexpected commercial_subtype: %#v", property.CommercialSubtype)
	}
	if property.AreaTotal == nil || *property.AreaTotal != 88.7 {
		t.Fatalf("unexpected area_total: %#v", property.AreaTotal)
	}
}

func TestParseRejectsRentOnlyFixture(t *testing.T) {
	parser := NewParser()
	server := fixtureServer(t, "rent_lot.html")
	defer server.Close()

	_, err := parser.Parse(context.Background(), server.URL+"/AP/NBT/PurchaseView/9/0/0/3")
	if err == nil {
		t.Fatal("expected rent-only lot to be rejected")
	}
}

func fixtureServer(t *testing.T, fixtureName string) *httptest.Server {
	t.Helper()

	fixturePath := filepath.Join("..", "..", "..", "..", "testdata", "parsers", "sberbankast", fixtureName)
	payload, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("failed to read fixture: %v", err)
	}

	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write(payload)
	}))
}
