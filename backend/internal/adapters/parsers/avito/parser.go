package avito

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/mlanalisator/backend/internal/adapters/parsers/listinghtml"
	"github.com/mlanalisator/backend/internal/domain"
)

type Parser struct {
	fetcher listinghtml.Fetcher
}

func NewParser() *Parser {
	return &Parser{fetcher: listinghtml.NewHTTPFetcher()}
}

func (p *Parser) Name() domain.SourceName {
	return domain.SourceNameAvito
}

func (p *Parser) Supports(rawURL string) bool {
	return strings.Contains(strings.ToLower(rawURL), "avito.ru")
}

func (p *Parser) Parse(ctx context.Context, rawURL string) (domain.Property, error) {
	markup, err := p.fetcher.Fetch(ctx, rawURL)
	if err != nil {
		return domain.Property{}, fmt.Errorf("fetch avito html: %w", err)
	}

	valuationType, ok := listinghtml.DetectValuationType(rawURL, markup)
	if !ok {
		return domain.Property{}, fmt.Errorf("parse avito html: data-type not found")
	}

	property, err := buildProperty(rawURL, markup, valuationType)
	if err != nil {
		return domain.Property{}, fmt.Errorf("parse avito html: %w", err)
	}

	property.SourceName = domain.SourceNameAvito
	property.SourceURL = &rawURL
	return property, nil
}

func buildProperty(rawURL string, markup string, valuationTypeRaw string) (domain.Property, error) {
	switch valuationTypeRaw {
	case "residential":
		return buildResidential(rawURL, markup)
	case "commercial":
		return buildCommercial(rawURL, markup)
	default:
		return domain.Property{}, fmt.Errorf("unsupported valuation type %q", valuationTypeRaw)
	}
}

func buildResidential(rawURL string, markup string) (domain.Property, error) {
	propertyType := inferResidentialPropertyType(markup, "apartment")
	// If HTML gave us nothing (Avito blocked), infer property type from URL
	if strings.TrimSpace(markup) == "" || propertyType == "apartment" {
		propertyType = inferPropertyTypeFromURL(rawURL, propertyType)
	}

	address, district, latitude, longitude, areaTotal, rooms, floor, floorsTotal, condition, listingPrice, err := parseCoreResidentialFields(markup)
	if err != nil {
		if !strings.Contains(err.Error(), "area_total field is required") {
			return domain.Property{}, err
		}
	}

	urlArea, urlRooms, urlFloor, urlFloorsTotal := inferResidentialFieldsFromURL(rawURL)
	if areaTotal == nil {
		areaTotal = urlArea
	}
	// Fallback: extract city/district from URL path when HTML has no location
	if address == nil && district == nil {
		address, district = inferLocationFromURL(rawURL)
	}
	if rooms == nil {
		rooms = urlRooms
	}
	if floor == nil {
		floor = urlFloor
	}
	if floorsTotal == nil {
		floorsTotal = urlFloorsTotal
	}
	if areaTotal == nil {
		return domain.Property{}, fmt.Errorf("area_total field is required")
	}

	return domain.Property{
		SourceURL:     &rawURL,
		ValuationType: domain.ValuationTypeResidential,
		PropertyType:  stringPtr(propertyType),
		Address:       address,
		District:      district,
		Latitude:      latitude,
		Longitude:     longitude,
		AreaTotal:     areaTotal,
		Rooms:         rooms,
		Floor:         floor,
		FloorsTotal:   floorsTotal,
		Condition:     condition,
		ListingPrice:  listingPrice,
	}, nil
}

func buildCommercial(rawURL string, markup string) (domain.Property, error) {
	propertyType := "commercial_unit"
	subtype, _ := listinghtml.ExtractField(markup, "commercial_subtype")
	address, district, latitude, longitude, areaTotal, floor, floorsTotal, condition, listingPrice, err := parseCoreCommercialFields(markup)
	if err != nil {
		if !strings.Contains(err.Error(), "area_total field is required") {
			return domain.Property{}, err
		}
	}

	urlArea, urlFloor, urlFloorsTotal := inferCommercialFieldsFromURL(rawURL)
	if areaTotal == nil {
		areaTotal = urlArea
	}
	// Fallback: extract city/district from URL path when HTML has no location
	if address == nil && district == nil {
		address, district = inferLocationFromURL(rawURL)
	}
	if floor == nil {
		floor = urlFloor
	}
	if floorsTotal == nil {
		floorsTotal = urlFloorsTotal
	}
	if areaTotal == nil {
		return domain.Property{}, fmt.Errorf("area_total field is required")
	}

	return domain.Property{
		SourceURL:         &rawURL,
		ValuationType:     domain.ValuationTypeCommercial,
		PropertyType:      &propertyType,
		CommercialSubtype: stringPtr(fallbackCommercialSubtype(subtype, markup)),
		Address:           address,
		District:          district,
		Latitude:          latitude,
		Longitude:         longitude,
		AreaTotal:         areaTotal,
		Floor:             floor,
		FloorsTotal:       floorsTotal,
		Condition:         condition,
		ListingPrice:      listingPrice,
	}, nil
}

func parseCoreResidentialFields(markup string) (*string, *string, *float64, *float64, *float64, *int, *int, *int, *string, *float64, error) {
	address := optionalString(markup, "address")
	district := optionalString(markup, "district")
	latitude, err := optionalFloat(markup, "latitude")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	longitude, err := optionalFloat(markup, "longitude")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	areaTotal, err := requiredFloat(markup, "area_total")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}

	rooms, err := optionalInt(markup, "rooms")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	floor, err := optionalInt(markup, "floor")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	floorsTotal, err := optionalInt(markup, "floors_total")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	condition := optionalString(markup, "condition")
	listingPrice, err := optionalFloat(markup, "listing_price")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}

	return address, district, latitude, longitude, areaTotal, rooms, floor, floorsTotal, condition, listingPrice, nil
}

func parseCoreCommercialFields(markup string) (*string, *string, *float64, *float64, *float64, *int, *int, *string, *float64, error) {
	address := optionalString(markup, "address")
	district := optionalString(markup, "district")
	latitude, err := optionalFloat(markup, "latitude")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	longitude, err := optionalFloat(markup, "longitude")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	areaTotal, err := requiredFloat(markup, "area_total")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}

	floor, err := optionalInt(markup, "floor")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	floorsTotal, err := optionalInt(markup, "floors_total")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}
	condition := optionalString(markup, "condition")
	listingPrice, err := optionalFloat(markup, "listing_price")
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, nil, nil, err
	}

	return address, district, latitude, longitude, areaTotal, floor, floorsTotal, condition, listingPrice, nil
}

func requiredField(markup string, name string) (*string, error) {
	value, ok := listinghtml.ExtractField(markup, name)
	if !ok {
		return nil, fmt.Errorf("%s field is required", name)
	}
	return &value, nil
}

func requiredFloat(markup string, name string) (*float64, error) {
	value, ok := listinghtml.ExtractField(markup, name)
	if !ok {
		return nil, fmt.Errorf("%s field is required", name)
	}
	return listinghtml.ParseFloat64(value)
}

func optionalFloat(markup string, name string) (*float64, error) {
	value, ok := listinghtml.ExtractField(markup, name)
	if !ok {
		return nil, nil
	}
	return listinghtml.ParseFloat64(value)
}

func optionalInt(markup string, name string) (*int, error) {
	value, ok := listinghtml.ExtractField(markup, name)
	if !ok {
		return nil, nil
	}
	return listinghtml.ParseInt(value)
}

func optionalString(markup string, name string) *string {
	value, ok := listinghtml.ExtractField(markup, name)
	if !ok {
		return nil
	}
	return &value
}

func inferResidentialPropertyType(markup string, fallback string) string {
	title, ok := listinghtml.ExtractTitle(markup)
	if !ok {
		return fallback
	}

	title = strings.ToLower(title)
	switch {
	case strings.Contains(title, "studio"), strings.Contains(title, "студ"):
		return "studio"
	case strings.Contains(title, "apartment"), strings.Contains(title, "квартир"), strings.Contains(title, "апартамент"):
		return "apartment"
	default:
		return fallback
	}
}

func fallbackCommercialSubtype(subtype string, markup string) string {
	if subtype != "" {
		return subtype
	}

	title, ok := listinghtml.ExtractTitle(markup)
	if !ok {
		return "commercial_unit"
	}

	title = strings.ToLower(title)
	switch {
	case strings.Contains(title, "office"), strings.Contains(title, "офис"):
		return "office"
	case strings.Contains(title, "retail"), strings.Contains(title, "торгов"):
		return "retail"
	case strings.Contains(title, "свободного назначения"):
		return "free_use"
	default:
		return "commercial_unit"
	}
}

func stringPtr(value string) *string {
	return &value
}

// inferLocationFromURL extracts city and district from Avito URL path segments.
// Example: /sankt-peterburg_sestroretsk/kvartiry/... -> address="Sankt Peterburg, Sestroretsk", district="Sestroretsk"
func inferLocationFromURL(rawURL string) (*string, *string) {
	slug := normalizedURLSlug(rawURL)
	slug = strings.TrimPrefix(slug, "/")
	parts := strings.Split(slug, "/")
	if len(parts) == 0 || parts[0] == "" {
		return nil, nil
	}

	locationSlug := parts[0]
	slugParts := strings.Split(locationSlug, "_")
	if len(slugParts) < 2 {
		// Single segment (e.g. "moskva") — treat as city, no district
		city := titleWords(strings.ReplaceAll(locationSlug, "-", " "))
		return &city, nil
	}

	districtRaw := strings.ReplaceAll(slugParts[len(slugParts)-1], "-", " ")
	cityRaw := strings.ReplaceAll(strings.Join(slugParts[:len(slugParts)-1], " "), "-", " ")

	district := titleWords(districtRaw)
	city := titleWords(cityRaw)

	if district == "" {
		return &city, nil
	}

	fullAddress := city + ", " + district
	return &fullAddress, &district
}

func titleWords(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
		}
	}
	return strings.Join(words, " ")
}

// inferPropertyTypeFromURL detects residential property type from Avito URL slug.
// Examples: "apartamenty-studiya" → "studio", "kvartira" → "apartment", "2-k._kvartira" → "apartment"
func inferPropertyTypeFromURL(rawURL string, fallback string) string {
	slug := normalizedURLSlug(rawURL)
	slugLower := strings.ToLower(slug)

	switch {
	case strings.Contains(slugLower, "studiya"),
		strings.Contains(slugLower, "studi"),
		strings.Contains(slugLower, "studio"):
		return "studio"
	case strings.Contains(slugLower, "kvartir"),
		strings.Contains(slugLower, "apartament"),
		strings.Contains(slugLower, "apartment"),
		strings.Contains(slugLower, "flat"):
		return "apartment"
	default:
		return fallback
	}
}

func inferResidentialFieldsFromURL(rawURL string) (*float64, *int, *int, *int) {
	slug := normalizedURLSlug(rawURL)

	area := extractFloatFromText(slug, `([0-9]+(?:[.,][0-9]+)?)_m(?:_|$)`)
	// Avito encodes area in tenths of m² (e.g. 315 = 31.5 m², 211 = 21.1 m²)
	if area != nil {
		re := regexp.MustCompile(`([0-9]+(?:[.,][0-9]+)?)_m(?:_|$)`)
		if matches := re.FindStringSubmatch(slug); len(matches) >= 2 {
			raw := matches[1]
			if !strings.Contains(raw, ".") && !strings.Contains(raw, ",") {
				corrected := *area / 10.0
				area = &corrected
			}
		}
	}

	rooms := extractIntFromText(slug, `([0-9]+)-k\.`)
	if rooms == nil {
		rooms = extractIntFromText(slug, `([0-9]+)-k_`)
	}
	floor, floorsTotal := extractFloorPairFromText(slug)
	return area, rooms, floor, floorsTotal
}

func inferCommercialFieldsFromURL(rawURL string) (*float64, *int, *int) {
	slug := normalizedURLSlug(rawURL)
	area := extractFloatFromText(slug, `([0-9]+(?:[.,][0-9]+)?)_m(?:_|$)`)
	// Avito encodes area in tenths of m²
	if area != nil {
		re := regexp.MustCompile(`([0-9]+(?:[.,][0-9]+)?)_m(?:_|$)`)
		if matches := re.FindStringSubmatch(slug); len(matches) >= 2 {
			raw := matches[1]
			if !strings.Contains(raw, ".") && !strings.Contains(raw, ",") {
				corrected := *area / 10.0
				area = &corrected
			}
		}
	}

	floor, floorsTotal := extractFloorPairFromText(slug)
	return area, floor, floorsTotal
}

func normalizedURLSlug(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return strings.ToLower(rawURL)
	}
	path, err := url.PathUnescape(parsed.Path)
	if err != nil {
		path = parsed.Path
	}
	return strings.ToLower(path)
}

func extractFloatFromText(value string, pattern string) *float64 {
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(value)
	if len(matches) < 2 {
		return nil
	}
	result, err := listinghtml.ParseFloat64(matches[1])
	if err != nil {
		return nil
	}
	return result
}

func extractIntFromText(value string, pattern string) *int {
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(value)
	if len(matches) < 2 {
		return nil
	}
	result, err := listinghtml.ParseInt(matches[1])
	if err != nil {
		return nil
	}
	return result
}

func extractFloorPairFromText(value string) (*int, *int) {
	re := regexp.MustCompile(`_([0-9]+)/([0-9]+)_et`)
	matches := re.FindStringSubmatch(value)
	if len(matches) < 3 {
		re = regexp.MustCompile(`_([0-9]+)_iz_([0-9]+)_et`)
		matches = re.FindStringSubmatch(value)
		if len(matches) < 3 {
			return nil, nil
		}
	}

	floor, err := listinghtml.ParseInt(matches[1])
	if err != nil {
		return nil, nil
	}
	floorsTotal, err := listinghtml.ParseInt(matches[2])
	if err != nil {
		return floor, nil
	}
	return floor, floorsTotal
}