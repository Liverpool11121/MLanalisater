package sberbankast

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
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
	return domain.SourceNameSberAST
}

func (p *Parser) Supports(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "utp.sberbank-ast.ru" ||
		host == "sberbank-ast.ru" ||
		strings.HasSuffix(host, ".sberbank-ast.ru")
}

func (p *Parser) Parse(ctx context.Context, rawURL string) (domain.Property, error) {
	markup, err := p.fetcher.Fetch(ctx, rawURL)
	if err != nil {
		return domain.Property{}, fmt.Errorf("fetch sberbank-ast html: %w", err)
	}

	property, err := buildProperty(rawURL, markup)
	if err != nil {
		return domain.Property{}, fmt.Errorf("parse sberbank-ast html: %w", err)
	}

	property.SourceName = domain.SourceNameSberAST
	property.SourceURL = &rawURL
	return property, nil
}

func buildProperty(rawURL string, markup string) (domain.Property, error) {
	text := listinghtml.StripAndNormalize(markup)
	lower := strings.ToLower(text)
	if isRentOnly(lower) {
		return domain.Property{}, fmt.Errorf("%w: rent-only sberbank-ast lot is not supported", domain.ErrValidation)
	}

	valuationType, propertyType, subtype, ok := classifyLot(lower)
	if !ok {
		return domain.Property{}, fmt.Errorf("%w: sberbank-ast lot is not a supported real-estate sale", domain.ErrValidation)
	}

	area := extractArea(text)
	if area == nil {
		return domain.Property{}, fmt.Errorf("%w: area_total field is required", domain.ErrValidation)
	}

	address := extractAddress(text)
	district := extractRegionOrDistrict(text)
	cadastralNumber := extractCadastralNumber(text)
	if address == nil && cadastralNumber != nil {
		value := "Кадастровый номер " + *cadastralNumber
		address = &value
	}
	if address == nil && district == nil {
		return domain.Property{}, fmt.Errorf("%w: address or district is required", domain.ErrValidation)
	}

	price := extractListingPrice(text)
	condition := inferCondition(lower)
	rooms := extractRooms(text)

	property := domain.Property{
		SourceURL:     &rawURL,
		ValuationType: valuationType,
		PropertyType:  &propertyType,
		Address:       address,
		District:      district,
		AreaTotal:     area,
		Rooms:         rooms,
		Condition:     condition,
		ListingPrice:  price,
	}
	if valuationType == domain.ValuationTypeCommercial {
		property.CommercialSubtype = &subtype
		property.Rooms = nil
	}
	return property, nil
}

func isRentOnly(lower string) bool {
	return strings.Contains(lower, "аренд") && !strings.Contains(lower, "продаж")
}

func classifyLot(lower string) (domain.ValuationType, string, string, bool) {
	switch {
	case containsAny(lower, "квартира", "квартиры", "жилое помещение", "жилого помещения"):
		return domain.ValuationTypeResidential, "apartment", "", true
	case containsAny(lower, "земельный участок", "нежилое", "здание", "помещение", "гараж", "имущественный комплекс", "объект недвижимости"):
		return domain.ValuationTypeCommercial, "commercial_unit", inferCommercialSubtype(lower), true
	default:
		return "", "", "", false
	}
}

func inferCommercialSubtype(lower string) string {
	switch {
	case strings.Contains(lower, "офис"):
		return "office"
	case containsAny(lower, "торговое помещение", "street retail", "магазин"):
		return "retail"
	default:
		return "free_use"
	}
}

func extractArea(text string) *float64 {
	patterns := []string{
		`(?i)(?:общей\s+)?площад(?:ью|ь)[^0-9]{0,30}([0-9]+(?:[,.][0-9]+)?)\s*(?:кв\.?\s*м|м2|м²|га)`,
		`(?i)([0-9]+(?:[,.][0-9]+)?)\s*(?:кв\.?\s*м|м2|м²)`,
	}
	for _, pattern := range patterns {
		re := regexp.MustCompile(pattern)
		matches := re.FindStringSubmatch(text)
		if len(matches) < 2 {
			continue
		}
		value := parseNumber(matches[1])
		if value != nil && *value > 0 {
			return value
		}
	}
	return nil
}

func extractAddress(text string) *string {
	patterns := []string{
		`(?i)(?:расположенн(?:ый|ое|ая|ые)\s+по\s+адресу|адрес(?:\s+объекта)?)[\s:,-]+([^.;]{12,220})`,
		`(?i)(?:местонахождение|место нахождения)[\s:,-]+([^.;]{12,220})`,
	}
	for _, pattern := range patterns {
		if value := extractText(pattern, text); value != nil {
			return value
		}
	}
	return nil
}

func extractRegionOrDistrict(text string) *string {
	if value := extractText(`(?i)(?:регион|субъект\s+рф)[\s:,-]+([^.;]{4,80})`, text); value != nil {
		return value
	}
	for _, pattern := range []string{
		`(?i)([А-ЯЁA-Z][А-ЯЁа-яёA-Za-z\-\s]{2,60}\s+область)`,
		`(?i)([А-ЯЁA-Z][А-ЯЁа-яёA-Za-z\-\s]{2,60}\s+край)`,
		`(?i)(Республика\s+[А-ЯЁA-Z][А-ЯЁа-яёA-Za-z\-\s]{2,60})`,
	} {
		if value := extractText(pattern, text); value != nil {
			return value
		}
	}
	return nil
}

func extractCadastralNumber(text string) *string {
	return extractText(`(?i)(?:кадастров(?:ый|ым)?\s+номер(?:ом)?|кн)[\s:№-]*([0-9]{2}:[0-9:]+)`, text)
}

func extractListingPrice(text string) *float64 {
	values := make([]float64, 0)
	for _, pattern := range []string{
		`(?i)(?:начальн(?:ая|ый)|цена|стоимость)[^0-9]{0,40}([0-9][0-9\s.,]{3,})\s*(?:₽|руб)`,
		`(?i)([0-9][0-9\s.,]{3,})\s*(?:₽|руб)`,
	} {
		re := regexp.MustCompile(pattern)
		for _, match := range re.FindAllStringSubmatch(text, -1) {
			if len(match) < 2 {
				continue
			}
			parsed := parseNumber(match[1])
			if parsed != nil {
				values = append(values, *parsed)
			}
		}
		if len(values) > 0 {
			break
		}
	}
	if len(values) == 0 {
		return nil
	}
	best := values[0]
	for _, value := range values[1:] {
		if value > best {
			best = value
		}
	}
	return &best
}

func inferCondition(lower string) *string {
	value := ""
	switch {
	case containsAny(lower, "требует ремонта", "без отделки", "аварийн"):
		value = "shell_and_core"
	case containsAny(lower, "хорошее состояние", "удовлетворительное состояние"):
		value = "good"
	}
	if value == "" {
		return nil
	}
	return &value
}

func extractRooms(text string) *int {
	value := extractText(`(?i)([0-9]+)[-\s]комн`, text)
	if value == nil {
		return nil
	}
	parsed, err := strconv.Atoi(*value)
	if err != nil {
		return nil
	}
	return &parsed
}

func extractText(pattern string, text string) *string {
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(text)
	if len(matches) < 2 {
		return nil
	}
	value := strings.TrimSpace(matches[1])
	value = strings.Trim(value, " ,.;:-")
	if value == "" {
		return nil
	}
	return &value
}

func parseNumber(value string) *float64 {
	normalized := strings.ReplaceAll(strings.TrimSpace(value), "\u00a0", "")
	normalized = strings.ReplaceAll(normalized, " ", "")
	normalized = strings.ReplaceAll(normalized, ",", ".")
	parsed, err := strconv.ParseFloat(normalized, 64)
	if err != nil {
		return nil
	}
	return &parsed
}

func containsAny(value string, variants ...string) bool {
	for _, variant := range variants {
		if strings.Contains(value, variant) {
			return true
		}
	}
	return false
}