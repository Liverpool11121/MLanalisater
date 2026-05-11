package listinghtml

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Fetcher interface {
	Fetch(ctx context.Context, rawURL string) (string, error)
}

type HTTPFetcher struct {
	client  *http.Client
	mode    string
	browser *BrowserFetcher
}

type BrowserFetcher struct {
	binaryPath string
}

func NewHTTPFetcher() *HTTPFetcher {
	return &HTTPFetcher{
		client: &http.Client{Timeout: 20 * time.Second},
		mode:   strings.ToLower(strings.TrimSpace(envOrDefault("LISTING_HTML_FETCH_MODE", "auto"))),
		browser: &BrowserFetcher{
			binaryPath: detectBrowserBinary(),
		},
	}
}

func (f *HTTPFetcher) Fetch(ctx context.Context, rawURL string) (string, error) {
	switch f.mode {
	case "browser":
		return f.fetchViaBrowser(ctx, rawURL)
	case "http":
		return f.fetchViaHTTP(ctx, rawURL)
	default:
		if shouldPreferHTTP(rawURL) {
			return f.fetchViaHTTP(ctx, rawURL)
		}
		if markup, err := f.fetchViaHTTP(ctx, rawURL); err == nil {
			return markup, nil
		} else if !shouldFallbackToBrowser(err) {
			return "", nil
		}
		if markup, err := f.fetchViaBrowser(ctx, rawURL); err == nil && markup != "" {
			return markup, nil
		}
		return "", nil
	}
}

func (f *HTTPFetcher) fetchViaHTTP(ctx context.Context, rawURL string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}

	request.Header.Set("User-Agent", browserUserAgent())
	request.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	request.Header.Set("Accept-Language", "ru-RU,ru;q=0.9,en;q=0.8")
	request.Header.Set("Accept-Encoding", "gzip, deflate, br")
	request.Header.Set("Cache-Control", "no-cache")
	request.Header.Set("Pragma", "no-cache")
	request.Header.Set("Sec-Fetch-Dest", "document")
	request.Header.Set("Sec-Fetch-Mode", "navigate")
	request.Header.Set("Sec-Fetch-Site", "none")
	request.Header.Set("Sec-Fetch-User", "?1")
	request.Header.Set("Upgrade-Insecure-Requests", "1")

	response, err := f.client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		return "", err
	}

	if response.StatusCode == http.StatusTooManyRequests {
		return "", fmt.Errorf("unexpected status code 429: source blocked automated request")
	}
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("unexpected status code %d", response.StatusCode)
	}

	return string(body), nil
}

func (f *HTTPFetcher) fetchViaBrowser(ctx context.Context, rawURL string) (string, error) {
	return f.browser.Fetch(ctx, rawURL)
}

func (f *BrowserFetcher) Fetch(ctx context.Context, rawURL string) (string, error) {
	if f.binaryPath == "" {
		return "", errors.New("no local browser binary found for headless fetch")
	}

	args := []string{
		"--headless=new",
		"--disable-gpu",
		"--no-sandbox",
		"--disable-dev-shm-usage",
		"--disable-automation",
		"--disable-crash-reporter",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-background-networking",
		"--disable-background-timer-throttling",
		"--disable-blink-features=AutomationControlled",
		"--disable-features=TranslateUI,OptimizationHints,MediaRouter,IsolateOrigins,site-per-process",
		"--window-size=1920,1080",
		"--lang=ru-RU",
		"--virtual-time-budget=" + envOrDefault("LISTING_HTML_BROWSER_BUDGET_MS", "5000"),
		"--user-agent=" + browserUserAgent(),
		"--dump-dom",
		rawURL,
	}

	command := exec.CommandContext(ctx, f.binaryPath, args...)
	output, err := command.CombinedOutput()
	if err != nil {
		return "", nil
	}

	markup := string(output)
	if StripAndNormalize(markup) == "" {
		return "", nil
	}

	if isWAFBlock(markup) {
		return "", nil
	}

	return markup, nil
}

func isWAFBlock(markup string) bool {
	lower := strings.ToLower(markup)
	return strings.Contains(lower, "waf_block") ||
		strings.Contains(lower, "подозрительный трафик") ||
		strings.Contains(lower, "suspicious traffic") ||
		strings.Contains(lower, "captcha") ||
		strings.Contains(lower, "cf-browser-verification") ||
		strings.Contains(lower, "_cf_chl") ||
		(strings.Contains(lower, "<title>") &&
			strings.Contains(lower, "ошибка") &&
			!strings.Contains(lower, "квартир"))
}

func isWAFError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "waf") ||
		strings.Contains(msg, "captcha") ||
		strings.Contains(msg, "blocked the request")
}

func DetectValuationType(rawURL string, markup string) (string, bool) {
	if value, ok := ExtractArticleDataType(markup); ok {
		return value, true
	}

	lowerURL := strings.ToLower(rawURL)
	switch {
	case strings.Contains(lowerURL, "/sale/flat/"),
		strings.Contains(lowerURL, "/kvartiry/"),
		strings.Contains(lowerURL, "/flat/"):
		return "residential", true
	case strings.Contains(lowerURL, "/sale/commercial/"),
		strings.Contains(lowerURL, "kommercheskaya_nedvizhimost"),
		strings.Contains(lowerURL, "/commercial/"):
		return "commercial", true
	}

	title, _ := ExtractTitle(markup)
	lowerText := strings.ToLower(StripAndNormalize(title + " " + markup))
	switch {
	case containsAny(lowerText, "квартира", "студия", "апартамент", "апартаменты", "apartment", "studio"):
		return "residential", true
	case containsAny(lowerText, "коммер", "офис", "retail", "office", "торгов", "помещение"):
		return "commercial", true
	default:
		return "", false
	}
}

func ExtractArticleDataType(markup string) (string, bool) {
	if value, ok := extractAttribute(markup, `(?is)<article[^>]*\sdata-type=["']([^"']+)["'][^>]*>`); ok {
		return normalizeValuationType(value)
	}
	if value, ok := extractAttribute(markup, `(?is)"(?:valuationType|dataType|realtyType)"\s*:\s*"([^"]+)"`); ok {
		return normalizeValuationType(value)
	}
	return "", false
}

func ExtractTitle(markup string) (string, bool) {
	if value, ok := extractCleanValue(markup, `(?is)<h1[^>]*>(.*?)</h1>`); ok {
		return value, true
	}
	return extractCleanValue(markup, `(?is)<title[^>]*>(.*?)</title>`)
}

func ExtractField(markup string, field string) (string, bool) {
	pattern := fmt.Sprintf(`(?is)<[^>]*\sdata-field=["']%s["'][^>]*>(.*?)</[^>]+>`, regexp.QuoteMeta(field))
	if value, ok := extractCleanValue(markup, pattern); ok {
		return value, true
	}

	switch field {
	case "address":
		return extractAddress(markup)
	case "latitude":
		return extractLatitude(markup)
	case "longitude":
		return extractLongitude(markup)
	case "district":
		return extractDistrict(markup)
	case "area_total":
		return extractAreaTotal(markup)
	case "rooms":
		return extractRooms(markup)
	case "floor":
		floor, _, ok := extractFloorPair(markup)
		return floor, ok
	case "floors_total":
		_, floorsTotal, ok := extractFloorPair(markup)
		return floorsTotal, ok
	case "condition":
		return extractCondition(markup)
	case "listing_price":
		return extractListingPrice(markup)
	case "commercial_subtype":
		return extractCommercialSubtype(markup)
	default:
		return "", false
	}
}

func ParseFloat64(value string) (*float64, error) {
	normalized := normalizeNumericValue(value)
	if normalized == "" {
		return nil, nil
	}

	parsed, err := strconv.ParseFloat(normalized, 64)
	if err != nil {
		return nil, err
	}

	return &parsed, nil
}

func ParseInt(value string) (*int, error) {
	normalized := strings.TrimSpace(value)
	if normalized == "" {
		return nil, nil
	}

	parsed, err := strconv.Atoi(normalized)
	if err != nil {
		return nil, err
	}

	return &parsed, nil
}

func StripAndNormalize(value string) string {
	tagRe := regexp.MustCompile(`(?is)<[^>]+>`)
	spacesRe := regexp.MustCompile(`\s+`)
	cleaned := html.UnescapeString(tagRe.ReplaceAllString(value, " "))
	cleaned = strings.ReplaceAll(cleaned, "\u00a0", " ")
	cleaned = spacesRe.ReplaceAllString(cleaned, " ")
	return strings.TrimSpace(cleaned)
}

func extractAttribute(markup string, pattern string) (string, bool) {
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(markup)
	if len(matches) < 2 {
		return "", false
	}

	value := StripAndNormalize(matches[1])
	if value == "" {
		return "", false
	}

	return value, true
}

func extractCleanValue(markup string, pattern string) (string, bool) {
	return extractAttribute(markup, pattern)
}

func extractDistrict(markup string) (string, bool) {
	// JSON-LD structured data: addressRegion (common in Avito, Cian)
	if value, ok := extractAttribute(markup, `(?is)"addressRegion"\s*:\s*"([^"]+)"`); ok {
		return value, true
	}

	text := StripAndNormalize(markup)
	for _, pattern := range []string{
		`(?i)([A-Za-zА-Яа-яЁё\-]+(?:\s+[A-Za-zА-Яа-яЁё\-]+){0,2})\s+район`,
		`(?i)р-?н\s+([A-Za-zА-Яа-яЁё\-]+(?:\s+[A-Za-zА-Яа-яЁё\-]+){0,2})`,
		`(?i)район\s+([A-Za-zА-Яа-яЁё\-]+(?:\s+[A-Za-zА-Яа-яЁё\-]+){0,2})`,
		`(?i)([A-Za-zА-Яа-яЁё\-]+(?:\s+[A-Za-zА-Яа-яЁё\-]+){0,2})\s+district`,
	} {
		if value, ok := extractRegexValue(text, pattern); ok {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

func extractAddress(markup string) (string, bool) {
	// JSON-LD & embedded JSON: street address and locality
	for _, pattern := range []string{
		`(?is)"streetAddress"\s*:\s*"([^"]+)"`,
		`(?is)"address"\s*:\s*"([^"]{8,160})"`,
	} {
		if value, ok := extractAttribute(markup, pattern); ok {
			return value, true
		}
	}

	// addressLocality from JSON-LD (city name)
	for _, pattern := range []string{
		`(?is)"addressLocality"\s*:\s*"([^"]+)"`,
	} {
		if value, ok := extractAttribute(markup, pattern); ok {
			return value, true
		}
	}

	text := StripAndNormalize(markup)
	for _, pattern := range []string{
		`(?i)((?:санкт-петербург|ленинградская область)[^|]{8,120})`,
		`(?i)((?:st\. petersburg|saint petersburg)[^|]{8,120})`,
	} {
		if value, ok := extractRegexValue(text, pattern); ok {
			return strings.TrimSpace(value), true
		}
	}
	return "", false
}

func extractAreaTotal(markup string) (string, bool) {
	text := StripAndNormalize(markup)
	for _, pattern := range []string{
		`(?i)общая площадь[^0-9]{0,12}([0-9]+(?:[.,][0-9]+)?)\s*м`,
		`(?i)\b([0-9]+(?:[.,][0-9]+)?)\s*м²`,
		`(?i)\b([0-9]+(?:[.,][0-9]+)?)\s*m²`,
		`(?i)\b([0-9]+(?:[.,][0-9]+)?)\s*кв\.?\s*м`,
	} {
		if value, ok := extractRegexValue(text, pattern); ok {
			return value, true
		}
	}
	return "", false
}

func extractRooms(markup string) (string, bool) {
	text := StripAndNormalize(markup)
	for _, pattern := range []string{
		`(?i)\b([0-9]+)[-\s]комн`,
		`(?i)\b([0-9]+)-к\.`,
		`(?i)\bкомнат[^0-9]{0,12}([0-9]+)\b`,
	} {
		if value, ok := extractRegexValue(text, pattern); ok {
			return value, true
		}
	}
	return "", false
}

func extractFloorPair(markup string) (string, string, bool) {
	text := StripAndNormalize(markup)
	for _, pattern := range []string{
		`(?i)этаж[^0-9]{0,8}([0-9]+)\s*(?:из|/)\s*([0-9]+)`,
		`(?i)([0-9]+)\s*/\s*([0-9]+)\s*эт`,
	} {
		re := regexp.MustCompile(pattern)
		matches := re.FindStringSubmatch(text)
		if len(matches) >= 3 {
			return matches[1], matches[2], true
		}
	}
	return "", "", false
}

func extractCondition(markup string) (string, bool) {
	text := strings.ToLower(StripAndNormalize(markup))
	switch {
	case containsAny(text, "дизайнерский ремонт", "евроремонт", "с ремонтом", "чистовая отделка", "под ключ", "renovated"):
		return "renovated", true
	case containsAny(text, "с отделкой", "готовый ремонт", "fitted out", "fit-out"):
		return "fitted_out", true
	case containsAny(text, "без отделки", "предчистовая", "черновая", "shell and core"):
		return "shell_and_core", true
	case containsAny(text, "хорошее состояние", "косметический ремонт", "good"):
		return "good", true
	default:
		return "", false
	}
}

func extractListingPrice(markup string) (string, bool) {
	for _, pattern := range []string{
		`(?is)"price(?:Rur|Value|Amount)?"\s*:\s*"?([0-9][0-9\s.,]{4,})`,
		`(?is)"amount"\s*:\s*"([0-9][0-9\s.,]{4,})"`,
		`(?i)\b([0-9][0-9\s.,]{4,})\s*(?:₽|руб)`,
	} {
		values := extractAllRegexValues(markup, pattern)
		if best, ok := pickLargestNumber(values); ok {
			return best, true
		}
	}
	return "", false
}

func extractCommercialSubtype(markup string) (string, bool) {
	text := strings.ToLower(StripAndNormalize(markup))
	switch {
	case containsAny(text, "торгов", "retail", "street retail"):
		return "retail", true
	case containsAny(text, "офис", "office"):
		return "office", true
	case containsAny(text, "свободного назначения", "free use"):
		return "free_use", true
	default:
		return "", false
	}
}

func extractLatitude(markup string) (string, bool) {
	for _, pattern := range []string{
		`(?is)"latitude"\s*:\s*"?([0-9]{1,2}\.[0-9]+)`,
		`(?is)"lat"\s*:\s*"?([0-9]{1,2}\.[0-9]+)`,
	} {
		if value, ok := extractAttribute(markup, pattern); ok {
			return value, true
		}
	}
	return "", false
}

func extractLongitude(markup string) (string, bool) {
	for _, pattern := range []string{
		`(?is)"longitude"\s*:\s*"?([0-9]{1,2}\.[0-9]+)`,
		`(?is)"lng"\s*:\s*"?([0-9]{1,2}\.[0-9]+)`,
		`(?is)"lon"\s*:\s*"?([0-9]{1,2}\.[0-9]+)`,
	} {
		if value, ok := extractAttribute(markup, pattern); ok {
			return value, true
		}
	}
	return "", false
}

func extractRegexValue(value string, pattern string) (string, bool) {
	re := regexp.MustCompile(pattern)
	matches := re.FindStringSubmatch(value)
	if len(matches) < 2 {
		return "", false
	}
	cleaned := StripAndNormalize(matches[1])
	return cleaned, cleaned != ""
}

func extractAllRegexValues(value string, pattern string) []string {
	re := regexp.MustCompile(pattern)
	matches := re.FindAllStringSubmatch(value, -1)
	values := make([]string, 0, len(matches))
	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		cleaned := StripAndNormalize(match[1])
		if cleaned != "" {
			values = append(values, cleaned)
		}
	}
	return values
}

func pickLargestNumber(values []string) (string, bool) {
	bestRaw := ""
	bestValue := 0.0
	for _, value := range values {
		parsed, err := strconv.ParseFloat(normalizeNumericValue(value), 64)
		if err != nil {
			continue
		}
		if parsed > bestValue {
			bestValue = parsed
			bestRaw = normalizeNumericValue(value)
		}
	}
	return bestRaw, bestRaw != ""
}

func normalizeNumericValue(value string) string {
	value = strings.TrimSpace(value)
	value = strings.ReplaceAll(value, "\u00a0", "")
	value = strings.ReplaceAll(value, " ", "")
	value = strings.ReplaceAll(value, ",", ".")
	return value
}

func normalizeValuationType(value string) (string, bool) {
	lower := strings.ToLower(strings.TrimSpace(value))
	switch {
	case containsAny(lower, "residential", "flat", "apartment", "квартира", "жилая"):
		return "residential", true
	case containsAny(lower, "commercial", "office", "retail", "коммер"):
		return "commercial", true
	default:
		return "", false
	}
}

func containsAny(value string, variants ...string) bool {
	for _, variant := range variants {
		if strings.Contains(value, variant) {
			return true
		}
	}
	return false
}

func detectBrowserBinary() string {
	if configured := strings.TrimSpace(os.Getenv("LISTING_HTML_BROWSER_PATH")); configured != "" {
		if _, err := os.Stat(configured); err == nil {
			return configured
		}
	}

	candidates := []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}

	for _, binary := range []string{"msedge", "chrome", "chromium-browser", "chromium", "google-chrome"} {
		if resolved, err := exec.LookPath(binary); err == nil {
			return resolved
		}
	}

	return ""
}

func browserUserAgent() string {
	return "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/134.0.0.0 Safari/537.36"
}

func shouldPreferHTTP(rawURL string) bool {
	lower := strings.ToLower(rawURL)
	return strings.Contains(lower, "127.0.0.1") || strings.Contains(lower, "localhost")
}

func shouldFallbackToBrowser(err error) bool {
	if err == nil {
		return false
	}
	message := strings.ToLower(err.Error())
	return strings.Contains(message, "429") ||
		strings.Contains(message, "403") ||
		strings.Contains(message, "tls") ||
		strings.Contains(message, "unexpected eof") ||
		strings.Contains(message, "connection reset")
}

func envOrDefault(key string, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}