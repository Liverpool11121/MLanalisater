package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mlanalisator/backend/internal/adapters/memory"
	"github.com/mlanalisator/backend/internal/adapters/mlclient"
	"github.com/mlanalisator/backend/internal/adapters/parsers/avito"
	"github.com/mlanalisator/backend/internal/adapters/parsers/cian"
	"github.com/mlanalisator/backend/internal/application"
	"github.com/mlanalisator/backend/internal/domain"
)

func TestByPayloadContract(t *testing.T) {
	env := newTestEnv(t, false)
	defer env.apiServer.Close()

	response, err := http.Post(
		env.apiServer.URL+"/api/v1/valuation/by-payload",
		"application/json",
		bytes.NewBufferString(`{
			"valuation_type":"residential",
			"model_id":"tx_random_forest_v1",
			"property":{
				"property_type":"apartment",
				"district":"Primorsky",
				"area_total":42.5,
				"rooms":2,
				"floor":7,
				"floors_total":16,
				"condition":"renovated",
				"listing_price":8450000
			}
		}`),
	)
	if err != nil {
		t.Fatalf("POST by-payload failed: %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.StatusCode)
	}

	var payload map[string]any
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload["valuation_id"] == "" {
		t.Fatalf("valuation_id must be present")
	}
	if payload["p50"] == nil {
		t.Fatalf("p50 must be present")
	}
	if payload["model_id"] != "tx_random_forest_v1" {
		t.Fatalf("expected selected model_id to round-trip, got %#v", payload["model_id"])
	}
}

func TestByURLAndBatchFlow(t *testing.T) {
	env := newTestEnv(t, false)
	defer env.apiServer.Close()

	urls := []string{
		env.listingBaseURL + "/www.avito.ru/residential",
		env.listingBaseURL + "/www.cian.ru/commercial",
	}

	singleJobID := createAcceptedJob(t, env.apiServer.URL+"/api/v1/valuation/by-url", map[string]any{
		"url":      urls[0],
		"model_id": "tx_gradient_boosting_v1",
	})
	singleJob := pollJob(t, env.apiServer.URL, singleJobID)
	if singleJob["status"] != "done" {
		t.Fatalf("expected single URL job to be done, got %#v with error %#v", singleJob["status"], singleJob["error_message"])
	}
	if singleJob["valuation_id"] == "" {
		t.Fatalf("single URL job must have valuation_id")
	}
	if singleJob["model_id"] != "tx_gradient_boosting_v1" {
		t.Fatalf("expected job model_id to be preserved, got %#v", singleJob["model_id"])
	}

	batchJobID := createAcceptedJob(t, env.apiServer.URL+"/api/v1/batch", map[string]any{
		"urls":     urls,
		"model_id": "tx_ridge_v1",
	})
	batchJob := pollJob(t, env.apiServer.URL, batchJobID)
	if batchJob["status"] != "done" {
		t.Fatalf("expected batch job to be done, got %#v", batchJob["status"])
	}
	if int(batchJob["items_total"].(float64)) != 2 {
		t.Fatalf("expected items_total=2, got %#v", batchJob["items_total"])
	}
	if int(batchJob["items_succeeded"].(float64)) != 2 {
		t.Fatalf("expected items_succeeded=2, got %#v", batchJob["items_succeeded"])
	}
	if batchJob["model_id"] != "tx_ridge_v1" {
		t.Fatalf("expected batch model_id to be preserved, got %#v", batchJob["model_id"])
	}
	resultIDs, ok := batchJob["result_valuation_ids"].([]any)
	if !ok || len(resultIDs) != 2 {
		t.Fatalf("expected 2 result valuation ids, got %#v", batchJob["result_valuation_ids"])
	}
}

func TestBatchUploadFlow(t *testing.T) {
	env := newTestEnv(t, false)
	defer env.apiServer.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "batch.csv")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	_, _ = io.WriteString(part, "url\n"+env.listingBaseURL+"/www.avito.ru/residential\n"+env.listingBaseURL+"/www.cian.ru/commercial\n")
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	request, err := http.NewRequest(http.MethodPost, env.apiServer.URL+"/api/v1/batch/upload", &body)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	request.Header.Set("Content-Type", writer.FormDataContentType())

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("POST batch upload failed: %v", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202, got %d", response.StatusCode)
	}

	var accepted map[string]any
	if err := json.NewDecoder(response.Body).Decode(&accepted); err != nil {
		t.Fatalf("decode accepted response: %v", err)
	}
	if accepted["items_total"] == nil || int(accepted["items_total"].(float64)) != 2 {
		t.Fatalf("expected items_total=2, got %#v", accepted["items_total"])
	}
}

func TestAuthAndMetrics(t *testing.T) {
	env := newTestEnv(t, true)
	defer env.apiServer.Close()

	request, err := http.NewRequest(http.MethodPost, env.apiServer.URL+"/api/v1/valuation/by-payload", bytes.NewBufferString(`{"valuation_type":"residential","property":{"property_type":"apartment","district":"Primorsky","area_total":42.5}}`))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatalf("auth request failed: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", response.StatusCode)
	}

	metricsResponse, err := http.Get(env.apiServer.URL + "/metrics")
	if err != nil {
		t.Fatalf("metrics request failed: %v", err)
	}
	defer metricsResponse.Body.Close()
	body, _ := io.ReadAll(metricsResponse.Body)
	if !strings.Contains(string(body), "http_requests_total") {
		t.Fatalf("metrics payload missing counter output: %s", string(body))
	}
}

func TestModelListContract(t *testing.T) {
	env := newTestEnv(t, false)
	defer env.apiServer.Close()

	response, err := http.Get(env.apiServer.URL + "/api/v1/models")
	if err != nil {
		t.Fatalf("GET models failed: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", response.StatusCode)
	}

	var payload struct {
		Models []domain.ModelInfo `json:"models"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("decode models response: %v", err)
	}
	if len(payload.Models) == 0 || payload.Models[0].ID == "" {
		t.Fatalf("expected at least one model, got %#v", payload.Models)
	}
}

type testEnv struct {
	apiServer      *httptest.Server
	listingBaseURL string
}

func newTestEnv(t *testing.T, authEnabled bool) *testEnv {
	t.Helper()

	listingServer := newListingServer(t)
	mlServer := newMLServer()
	store := memory.NewStore()
	service := application.NewService(
		store,
		store,
		store,
		store,
		mlclient.NewHTTPClient(mlServer.URL, "", 2*time.Second, 1, 3, 10*time.Second),
		[]application.Parser{
			avito.NewParser(),
			cian.NewParser(),
		},
		25,
	)
	if err := store.UpsertMarketListings(t.Context(), []domain.MarketListing{
		{
			ListingID:     "seed_res_1",
			ValuationType: domain.ValuationTypeResidential,
			SourceName:    domain.SourceNameAvito,
			PropertyType:  ptrString("apartment"),
			District:      ptrString("Primorsky"),
			AreaTotal:     ptrFloat(41.0),
			Rooms:         ptrInt(2),
			Floor:         ptrInt(6),
			Condition:     ptrString("renovated"),
			ListingPrice:  ptrFloat(8300000),
			ObservedAt:    time.Now().UTC(),
		},
		{
			ListingID:     "seed_res_2",
			ValuationType: domain.ValuationTypeResidential,
			SourceName:    domain.SourceNameCian,
			PropertyType:  ptrString("apartment"),
			District:      ptrString("Primorsky"),
			AreaTotal:     ptrFloat(43.0),
			Rooms:         ptrInt(2),
			Floor:         ptrInt(8),
			Condition:     ptrString("good"),
			ListingPrice:  ptrFloat(8500000),
			ObservedAt:    time.Now().UTC(),
		},
		{
			ListingID:     "seed_res_3",
			ValuationType: domain.ValuationTypeResidential,
			SourceName:    domain.SourceNameAvito,
			PropertyType:  ptrString("apartment"),
			District:      ptrString("Primorsky"),
			AreaTotal:     ptrFloat(40.0),
			Rooms:         ptrInt(2),
			Floor:         ptrInt(5),
			Condition:     ptrString("good"),
			ListingPrice:  ptrFloat(8100000),
			ObservedAt:    time.Now().UTC(),
		},
		{
			ListingID:         "seed_com_1",
			ValuationType:     domain.ValuationTypeCommercial,
			SourceName:        domain.SourceNameAvito,
			CommercialSubtype: ptrString("retail"),
			District:          ptrString("Central"),
			AreaTotal:         ptrFloat(63.0),
			Floor:             ptrInt(1),
			Condition:         ptrString("shell_and_core"),
			ListingPrice:      ptrFloat(12800000),
			ObservedAt:        time.Now().UTC(),
		},
		{
			ListingID:         "seed_com_2",
			ValuationType:     domain.ValuationTypeCommercial,
			SourceName:        domain.SourceNameCian,
			CommercialSubtype: ptrString("retail"),
			District:          ptrString("Central"),
			AreaTotal:         ptrFloat(67.0),
			Floor:             ptrInt(1),
			Condition:         ptrString("fitted_out"),
			ListingPrice:      ptrFloat(13400000),
			ObservedAt:        time.Now().UTC(),
		},
		{
			ListingID:         "seed_com_3",
			ValuationType:     domain.ValuationTypeCommercial,
			SourceName:        domain.SourceNameAvito,
			CommercialSubtype: ptrString("retail"),
			District:          ptrString("Central"),
			AreaTotal:         ptrFloat(70.0),
			Floor:             ptrInt(2),
			Condition:         ptrString("fitted_out"),
			ListingPrice:      ptrFloat(13900000),
			ObservedAt:        time.Now().UTC(),
		},
	}); err != nil {
		t.Fatalf("seed listings: %v", err)
	}

	handler := NewRouter(
		service,
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		NewRequestIDGenerator(),
		NewMetricsCollector(),
		"test-api-key",
		authEnabled,
		true,
	)
	server := httptest.NewServer(handler)
	t.Cleanup(func() {
		listingServer.Close()
		mlServer.Close()
		server.Close()
	})
	return &testEnv{
		apiServer:      server,
		listingBaseURL: listingServer.URL,
	}
}

func newMLServer() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.URL.Path == "/internal/v1/models" {
			_, _ = writer.Write([]byte(`{"models":[{"id":"comparables_v1","display_name":"Comparables Engine v1","valuation_types":["residential","commercial"],"model_name":"comparables_engine_v1","model_version":"test","feature_schema_version":"v1","is_default":true}]}`))
			return
		}

		var predictRequest struct {
			ModelID string `json:"model_id"`
		}
		_ = json.NewDecoder(request.Body).Decode(&predictRequest)
		if predictRequest.ModelID == "" {
			predictRequest.ModelID = "comparables_v1"
		}
		_, _ = writer.Write([]byte(`{
			"valuation_method":"comparables_engine_v1",
			"model_id":"` + predictRequest.ModelID + `",
			"model_name":"integration_model",
			"model_version":"test",
			"feature_schema_version":"v1",
			"p10":8000000,
			"p50":9000000,
			"p90":10000000,
			"confidence_score":0.81,
			"factors":[{"name":"district","direction":"positive","strength":0.1,"description":"fixture"}],
			"summary":"integration fixture prediction",
			"comparables":[{"listing_id":"seed_res_1","source_name":"avito","district":"Primorsky","area_total":41.0,"rooms":2,"floor":6,"condition":"renovated","listing_price":8300000,"adjusted_price":8400000,"similarity_score":0.92,"match_reason":"same district"}],
			"data_source_summary":"local seed"
		}`))
	}))
}

func newListingServer(t *testing.T) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fixtureName := "residential_listing.html"
		sourceDir := "avito"
		if strings.Contains(request.URL.Path, "cian.ru") {
			sourceDir = "cian"
		}
		if strings.Contains(request.URL.Path, "commercial") {
			fixtureName = "commercial_listing.html"
		}

		fixturePath := filepath.Join("..", "..", "..", "testdata", "parsers", sourceDir, fixtureName)
		payload, err := os.ReadFile(fixturePath)
		if err != nil {
			http.Error(writer, err.Error(), http.StatusInternalServerError)
			return
		}

		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = writer.Write(payload)
	}))
}

func createAcceptedJob(t *testing.T, endpoint string, body map[string]any) string {
	t.Helper()

	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	response, err := http.Post(endpoint, "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("POST %s failed: %v", endpoint, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 from %s, got %d", endpoint, response.StatusCode)
	}

	var accepted map[string]any
	if err := json.NewDecoder(response.Body).Decode(&accepted); err != nil {
		t.Fatalf("decode accepted response: %v", err)
	}

	jobID, _ := accepted["job_id"].(string)
	if jobID == "" {
		t.Fatalf("job_id must be present in accepted response")
	}
	return jobID
}

func pollJob(t *testing.T, baseURL string, jobID string) map[string]any {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		response, err := http.Get(baseURL + "/api/v1/jobs/" + jobID)
		if err != nil {
			t.Fatalf("GET job failed: %v", err)
		}

		var job map[string]any
		if err := json.NewDecoder(response.Body).Decode(&job); err != nil {
			response.Body.Close()
			t.Fatalf("decode job payload: %v", err)
		}
		response.Body.Close()

		status, _ := job["status"].(string)
		if status == "done" || status == "failed" {
			return job
		}

		time.Sleep(50 * time.Millisecond)
	}

	t.Fatalf("job %s did not finish in time", jobID)
	return nil
}

func ptrString(value string) *string  { return &value }
func ptrInt(value int) *int           { return &value }
func ptrFloat(value float64) *float64 { return &value }
