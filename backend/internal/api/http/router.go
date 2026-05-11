package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/mlanalisator/backend/internal/application"
	"github.com/mlanalisator/backend/internal/domain"
)

type Handler struct {
	service            *application.Service
	logger             *slog.Logger
	requestIDGenerator *RequestIDGenerator
	metrics            *MetricsCollector
	apiKey             string
	authEnabled        bool
	asyncInProcess     bool
}

type contextKey string

const requestIDKey contextKey = "request_id"

type RequestIDGenerator struct{}

func NewRequestIDGenerator() *RequestIDGenerator {
	return &RequestIDGenerator{}
}

func (g *RequestIDGenerator) New() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return "req_" + hex.EncodeToString(buf)
}

func NewRouter(
	service *application.Service,
	logger *slog.Logger,
	requestIDGenerator *RequestIDGenerator,
	metrics *MetricsCollector,
	apiKey string,
	authEnabled bool,
	asyncInProcess bool,
) http.Handler {
	handler := &Handler{
		service:            service,
		logger:             logger,
		requestIDGenerator: requestIDGenerator,
		metrics:            metrics,
		apiKey:             apiKey,
		authEnabled:        authEnabled,
		asyncInProcess:     asyncInProcess,
	}

	return handler
}

func (h *Handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	startedAt := time.Now()
	statusWriter := &statusWriter{ResponseWriter: writer, statusCode: http.StatusOK}
	requestID := request.Header.Get("X-Request-ID")
	if requestID == "" {
		requestID = h.requestIDGenerator.New()
	}

	ctx := context.WithValue(request.Context(), requestIDKey, requestID)
	request = request.WithContext(ctx)
	h.applyCORS(statusWriter)
	statusWriter.Header().Set("X-Request-ID", requestID)
	defer h.metrics.Record(request.Method, routePattern(request), statusWriter.statusCode, time.Since(startedAt))

	if request.Method == http.MethodOptions {
		statusWriter.WriteHeader(http.StatusNoContent)
		return
	}
	if h.authEnabled && h.requiresAuth(request) && request.Header.Get("X-API-Key") != h.apiKey {
		h.writeError(statusWriter, request, http.StatusUnauthorized, "unauthorized", "missing or invalid API key", nil)
		return
	}

	switch {
	case request.Method == http.MethodGet && request.URL.Path == "/healthz":
		h.healthz(statusWriter, request)
	case request.Method == http.MethodGet && request.URL.Path == "/metrics":
		h.metricsHandler(statusWriter, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/valuation/by-payload":
		h.evaluateByPayload(statusWriter, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/valuation/by-url":
		h.evaluateByURL(statusWriter, request)
	case request.Method == http.MethodGet && request.URL.Path == "/api/v1/models":
		h.listModels(statusWriter, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/batch":
		h.createBatch(statusWriter, request)
	case request.Method == http.MethodPost && request.URL.Path == "/api/v1/batch/upload":
		h.uploadBatch(statusWriter, request)
	case request.Method == http.MethodGet && strings.HasPrefix(request.URL.Path, "/api/v1/jobs/"):
		h.getJob(statusWriter, request)
	case request.Method == http.MethodGet && strings.HasPrefix(request.URL.Path, "/api/v1/valuation/"):
		h.getValuation(statusWriter, request)
	default:
		h.writeError(statusWriter, request, http.StatusNotFound, "not_found", "route not found", nil)
	}
}

func (h *Handler) applyCORS(writer http.ResponseWriter) {
	writer.Header().Set("Access-Control-Allow-Origin", "*")
	writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Request-ID, X-API-Key")
}

func (h *Handler) healthz(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) metricsHandler(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Content-Type", "text/plain; version=0.0.4")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write([]byte(h.metrics.RenderPrometheus()))
}

func (h *Handler) evaluateByPayload(writer http.ResponseWriter, request *http.Request) {
	var payload valuationByPayloadRequest
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
		h.writeError(writer, request, http.StatusBadRequest, "bad_request", "invalid JSON payload", nil)
		return
	}

	result, err := h.service.EvaluatePayload(request.Context(), payload.ValuationType, payload.Property, payload.ModelID, h.requestID(request))
	if err != nil {
		h.handleError(writer, request, err)
		return
	}

	writeJSON(writer, http.StatusOK, result)
}

func (h *Handler) evaluateByURL(writer http.ResponseWriter, request *http.Request) {
	var payload valuationByURLRequest
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
		h.writeError(writer, request, http.StatusBadRequest, "bad_request", "invalid JSON payload", nil)
		return
	}

	job, err := h.service.SubmitURL(request.Context(), payload.URL, payload.ModelID)
	if err != nil {
		h.handleError(writer, request, err)
		return
	}

	if h.asyncInProcess {
		h.service.StartURLJob(job.ID, h.requestID(request))
	}
	writeJSON(writer, http.StatusAccepted, acceptedResponse{
		JobID:  job.ID,
		Status: "accepted",
	})
}

func (h *Handler) listModels(writer http.ResponseWriter, request *http.Request) {
	models, err := h.service.ListModels(request.Context())
	if err != nil {
		h.handleError(writer, request, err)
		return
	}

	writeJSON(writer, http.StatusOK, map[string]any{"models": models})
}

func (h *Handler) getJob(writer http.ResponseWriter, request *http.Request) {
	jobID := strings.TrimPrefix(request.URL.Path, "/api/v1/jobs/")
	if jobID == "" || strings.Contains(jobID, "/") {
		h.writeError(writer, request, http.StatusNotFound, "not_found", "route not found", nil)
		return
	}

	job, err := h.service.GetJob(request.Context(), jobID)
	if err != nil {
		h.handleError(writer, request, err)
		return
	}

	writeJSON(writer, http.StatusOK, job)
}

func (h *Handler) getValuation(writer http.ResponseWriter, request *http.Request) {
	valuationID := strings.TrimPrefix(request.URL.Path, "/api/v1/valuation/")
	if valuationID == "" || strings.Contains(valuationID, "/") {
		h.writeError(writer, request, http.StatusNotFound, "not_found", "route not found", nil)
		return
	}

	result, err := h.service.GetValuation(request.Context(), valuationID)
	if err != nil {
		h.handleError(writer, request, err)
		return
	}

	writeJSON(writer, http.StatusOK, result)
}

func (h *Handler) createBatch(writer http.ResponseWriter, request *http.Request) {
	var payload batchRequest
	if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
		h.writeError(writer, request, http.StatusBadRequest, "bad_request", "invalid JSON payload", nil)
		return
	}

	job, err := h.service.SubmitBatch(request.Context(), payload.URLs, payload.ModelID)
	if err != nil {
		h.handleError(writer, request, err)
		return
	}

	if h.asyncInProcess {
		h.service.StartBatchJob(job.ID, h.requestID(request))
	}
	writeJSON(writer, http.StatusAccepted, acceptedResponse{
		JobID:  job.ID,
		Status: "accepted",
	})
}

func (h *Handler) uploadBatch(writer http.ResponseWriter, request *http.Request) {
	if err := request.ParseMultipartForm(8 << 20); err != nil {
		h.writeError(writer, request, http.StatusBadRequest, "bad_request", "invalid multipart payload", nil)
		return
	}

	file, _, err := request.FormFile("file")
	if err != nil {
		h.writeError(writer, request, http.StatusBadRequest, "bad_request", "missing CSV file in form field 'file'", nil)
		return
	}
	defer file.Close()

	urls, err := parseBatchCSV(file)
	if err != nil {
		h.writeError(writer, request, http.StatusBadRequest, "bad_request", err.Error(), nil)
		return
	}

	job, err := h.service.SubmitBatch(request.Context(), urls, request.FormValue("model_id"))
	if err != nil {
		h.handleError(writer, request, err)
		return
	}

	if h.asyncInProcess {
		h.service.StartBatchJob(job.ID, h.requestID(request))
	}
	writeJSON(writer, http.StatusAccepted, uploadAcceptedResponse{
		JobID:      job.ID,
		Status:     "accepted",
		ItemsTotal: len(urls),
	})
}

func (h *Handler) handleError(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrValidation):
		h.writeError(writer, request, http.StatusBadRequest, "validation_error", err.Error(), nil)
	case errors.Is(err, domain.ErrNotFound):
		h.writeError(writer, request, http.StatusNotFound, "not_found", err.Error(), nil)
	default:
		h.logger.Error("request failed", "request_id", h.requestID(request), "error", err)
		h.writeError(writer, request, http.StatusInternalServerError, "internal_error", "internal server error", nil)
	}
}

func (h *Handler) writeError(
	writer http.ResponseWriter,
	request *http.Request,
	statusCode int,
	code string,
	message string,
	details map[string]any,
) {
	writeJSON(writer, statusCode, errorEnvelope{
		RequestID: h.requestID(request),
		Error: errorBody{
			Code:    code,
			Message: message,
			Details: details,
		},
	})
}

func (h *Handler) requestID(request *http.Request) string {
	value, _ := request.Context().Value(requestIDKey).(string)
	return value
}

func writeJSON(writer http.ResponseWriter, statusCode int, payload any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(statusCode)
	_ = json.NewEncoder(writer).Encode(payload)
}

func (h *Handler) requiresAuth(request *http.Request) bool {
	if request.URL.Path == "/healthz" || request.URL.Path == "/metrics" {
		return false
	}
	return strings.HasPrefix(request.URL.Path, "/api/")
}

func routePattern(request *http.Request) string {
	switch {
	case request.URL.Path == "/healthz":
		return "/healthz"
	case request.URL.Path == "/metrics":
		return "/metrics"
	case request.URL.Path == "/api/v1/valuation/by-payload":
		return "/api/v1/valuation/by-payload"
	case request.URL.Path == "/api/v1/valuation/by-url":
		return "/api/v1/valuation/by-url"
	case request.URL.Path == "/api/v1/models":
		return "/api/v1/models"
	case request.URL.Path == "/api/v1/batch":
		return "/api/v1/batch"
	case request.URL.Path == "/api/v1/batch/upload":
		return "/api/v1/batch/upload"
	case strings.HasPrefix(request.URL.Path, "/api/v1/jobs/"):
		return "/api/v1/jobs/{job_id}"
	case strings.HasPrefix(request.URL.Path, "/api/v1/valuation/"):
		return "/api/v1/valuation/{valuation_id}"
	default:
		return "unmatched"
	}
}

func parseBatchCSV(reader io.Reader) ([]string, error) {
	rows, err := csv.NewReader(reader).ReadAll()
	if err != nil {
		return nil, errors.New("invalid CSV file")
	}
	if len(rows) == 0 {
		return nil, errors.New("csv file is empty")
	}

	startRow := 0
	urlColumn := 0
	if len(rows[0]) > 0 && strings.EqualFold(strings.TrimSpace(rows[0][0]), "url") {
		startRow = 1
	} else {
		for index, column := range rows[0] {
			if strings.EqualFold(strings.TrimSpace(column), "url") {
				startRow = 1
				urlColumn = index
				break
			}
		}
	}

	urls := make([]string, 0, len(rows)-startRow)
	for _, row := range rows[startRow:] {
		if len(row) == 0 {
			continue
		}
		if urlColumn >= len(row) {
			continue
		}
		value := strings.TrimSpace(row[urlColumn])
		if value == "" {
			continue
		}
		urls = append(urls, value)
	}

	if len(urls) == 0 {
		return nil, errors.New("csv must contain at least one url value")
	}
	return urls, nil
}
