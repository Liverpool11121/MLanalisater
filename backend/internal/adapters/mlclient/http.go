package mlclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/mlanalisator/backend/internal/domain"
)

type HTTPClient struct {
	baseURL             string
	apiKey              string
	maxRetries          int
	failureThreshold    int
	circuitOpenDuration time.Duration
	client              *http.Client
	mu                  sync.Mutex
	consecutiveFailures int
	circuitOpenedUntil  time.Time
}

func NewHTTPClient(
	baseURL string,
	apiKey string,
	timeout time.Duration,
	maxRetries int,
	failureThreshold int,
	circuitOpenDuration time.Duration,
) *HTTPClient {
	return &HTTPClient{
		baseURL:             strings.TrimRight(baseURL, "/"),
		apiKey:              apiKey,
		maxRetries:          max(1, maxRetries),
		failureThreshold:    max(1, failureThreshold),
		circuitOpenDuration: circuitOpenDuration,
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

func (c *HTTPClient) Predict(ctx context.Context, request domain.PredictRequest) (domain.PredictResponse, error) {
	if err := c.beforeAttempt(); err != nil {
		return domain.PredictResponse{}, err
	}

	body, err := json.Marshal(request)
	if err != nil {
		return domain.PredictResponse{}, err
	}

	var lastErr error
	for attempt := 1; attempt <= c.maxRetries; attempt++ {
		prediction, err := c.predictOnce(ctx, body)
		if err == nil {
			c.recordSuccess()
			return prediction, nil
		}

		lastErr = err
		c.recordFailure()
		if attempt < c.maxRetries {
			time.Sleep(time.Duration(attempt) * 150 * time.Millisecond)
		}
	}

	return domain.PredictResponse{}, lastErr
}

func (c *HTTPClient) ListModels(ctx context.Context) ([]domain.ModelInfo, error) {
	if err := c.beforeAttempt(); err != nil {
		return nil, err
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/internal/v1/models", nil)
	if err != nil {
		return nil, err
	}
	if c.apiKey != "" {
		httpRequest.Header.Set("X-Internal-API-Key", c.apiKey)
	}

	response, err := c.client.Do(httpRequest)
	if err != nil {
		c.recordFailure()
		return nil, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		c.recordFailure()
		return nil, fmt.Errorf("ml service returned status %d", response.StatusCode)
	}

	var payload struct {
		Models []domain.ModelInfo `json:"models"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		c.recordFailure()
		return nil, err
	}

	c.recordSuccess()
	return payload.Models, nil
}

func (c *HTTPClient) predictOnce(ctx context.Context, body []byte) (domain.PredictResponse, error) {
	httpRequest, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		c.baseURL+"/internal/v1/predict",
		bytes.NewReader(body),
	)
	if err != nil {
		return domain.PredictResponse{}, err
	}
	httpRequest.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		httpRequest.Header.Set("X-Internal-API-Key", c.apiKey)
	}

	response, err := c.client.Do(httpRequest)
	if err != nil {
		return domain.PredictResponse{}, err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return domain.PredictResponse{}, fmt.Errorf("ml service returned status %d", response.StatusCode)
	}

	var prediction domain.PredictResponse
	if err := json.NewDecoder(response.Body).Decode(&prediction); err != nil {
		return domain.PredictResponse{}, err
	}

	return prediction, nil
}

func (c *HTTPClient) beforeAttempt() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if !c.circuitOpenedUntil.IsZero() && time.Now().Before(c.circuitOpenedUntil) {
		return errors.New("ml circuit breaker is open")
	}
	if !c.circuitOpenedUntil.IsZero() && time.Now().After(c.circuitOpenedUntil) {
		c.circuitOpenedUntil = time.Time{}
	}

	return nil
}

func (c *HTTPClient) recordSuccess() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.consecutiveFailures = 0
	c.circuitOpenedUntil = time.Time{}
}

func (c *HTTPClient) recordFailure() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.consecutiveFailures++
	if c.consecutiveFailures >= c.failureThreshold {
		c.circuitOpenedUntil = time.Now().Add(c.circuitOpenDuration)
		c.consecutiveFailures = 0
	}
}

func max(left int, right int) int {
	if left > right {
		return left
	}
	return right
}
