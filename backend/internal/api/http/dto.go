package httpapi

import "github.com/mlanalisator/backend/internal/domain"

type valuationByPayloadRequest struct {
	ValuationType domain.ValuationType `json:"valuation_type"`
	ModelID       string               `json:"model_id,omitempty"`
	Property      domain.Property      `json:"property"`
}

type valuationByURLRequest struct {
	URL     string `json:"url"`
	ModelID string `json:"model_id,omitempty"`
}

type batchRequest struct {
	URLs    []string `json:"urls"`
	ModelID string   `json:"model_id,omitempty"`
}

type uploadAcceptedResponse struct {
	JobID      string `json:"job_id"`
	Status     string `json:"status"`
	ItemsTotal int    `json:"items_total"`
}

type acceptedResponse struct {
	JobID  string `json:"job_id"`
	Status string `json:"status"`
}

type errorEnvelope struct {
	RequestID string    `json:"request_id,omitempty"`
	Error     errorBody `json:"error"`
}

type errorBody struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}
