package listinghtml

import "testing"

func TestDetectValuationTypeFromURLFallback(t *testing.T) {
	value, ok := DetectValuationType("https://spb.cian.ru/sale/flat/327096246/", "<html><title>Продается квартира</title></html>")
	if !ok || value != "residential" {
		t.Fatalf("expected residential valuation type, got %q ok=%v", value, ok)
	}

	value, ok = DetectValuationType("https://www.avito.ru/sankt-peterburg/kommercheskaya_nedvizhimost/ofis_1", "<html><title>Офис</title></html>")
	if !ok || value != "commercial" {
		t.Fatalf("expected commercial valuation type, got %q ok=%v", value, ok)
	}
}

func TestExtractFieldFallbacksFromText(t *testing.T) {
	markup := `
	<html>
	  <head>
	    <title>Продается 2-комн. квартира, 51,94 м²</title>
	  </head>
	  <body>
	    Санкт-Петербург, Центральный район
	    Общая площадь 51,94 м²
	    Этаж 4 из 7
	    Чистовая отделка
	    19 300 000 ₽
	  </body>
	</html>`

	assertField(t, markup, "district", "Центральный")
	assertField(t, markup, "area_total", "51,94")
	assertField(t, markup, "rooms", "2")
	assertField(t, markup, "floor", "4")
	assertField(t, markup, "floors_total", "7")
	assertField(t, markup, "condition", "renovated")
	assertField(t, markup, "listing_price", "19300000")
}

func TestExtractCommercialSubtypeFallback(t *testing.T) {
	markup := `<html><title>Торговое помещение, 65 м²</title><body>street retail</body></html>`
	assertField(t, markup, "commercial_subtype", "retail")
}

func assertField(t *testing.T, markup string, field string, expected string) {
	t.Helper()

	value, ok := ExtractField(markup, field)
	if !ok {
		t.Fatalf("expected field %s to be extracted", field)
	}
	if value != expected {
		t.Fatalf("expected %s=%q, got %q", field, expected, value)
	}
}
