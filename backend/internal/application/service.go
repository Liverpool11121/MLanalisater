package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/mlanalisator/backend/internal/domain"
	"github.com/mlanalisator/backend/internal/ports"
)

type Parser interface {
	Name() domain.SourceName
	Supports(rawURL string) bool
	Parse(ctx context.Context, rawURL string) (domain.Property, error)
}

type Service struct {
	properties         ports.PropertyRepository
	valuations         ports.ValuationRepository
	jobs               ports.JobRepository
	listings           ports.MarketListingRepository
	predictor          ports.MLPredictor
	parsers            []Parser
	candidatePoolLimit int
}

func NewService(
	properties ports.PropertyRepository,
	valuations ports.ValuationRepository,
	jobs ports.JobRepository,
	listings ports.MarketListingRepository,
	predictor ports.MLPredictor,
	parsers []Parser,
	candidatePoolLimit int,
) *Service {
	return &Service{
		properties:         properties,
		valuations:         valuations,
		jobs:               jobs,
		listings:           listings,
		predictor:          predictor,
		parsers:            parsers,
		candidatePoolLimit: candidatePoolLimit,
	}
}

func (s *Service) EvaluatePayload(
	ctx context.Context,
	valuationType domain.ValuationType,
	property domain.Property,
	modelID string,
	requestID string,
) (domain.ValuationResult, error) {
	property.ID = newID("prop")
	property.SourceName = domain.SourceNameManual
	property.ValuationType = valuationType
	property.CreatedAt = time.Now().UTC()

	if err := domain.ValidatePropertyForValuation(valuationType, property); err != nil {
		return domain.ValuationResult{}, err
	}

	if err := s.properties.SaveProperty(ctx, property); err != nil {
		return domain.ValuationResult{}, err
	}

	candidatePool, err := s.listings.FindCandidatePool(ctx, valuationType, property, s.candidatePoolLimit)
	if err != nil {
		return domain.ValuationResult{}, err
	}

	prediction, err := s.predictor.Predict(ctx, domain.PredictRequest{
		ContractVersion: "1.0",
		ModelID:         normalizeModelID(modelID),
		ValuationType:   valuationType,
		Property:        property,
		Context: domain.PredictContext{
			Source:    domain.SourceNameManual,
			RequestID: optionalString(requestID),
		},
		CandidatePool: candidatePool,
	})
	if err != nil {
		return domain.ValuationResult{}, err
	}

	result := buildValuationResult(property, prediction)
	if err := s.valuations.SaveValuation(ctx, result); err != nil {
		return domain.ValuationResult{}, err
	}

	return result, nil
}

func (s *Service) SubmitURL(ctx context.Context, rawURL string, modelID string) (domain.Job, error) {
	if _, err := url.ParseRequestURI(rawURL); err != nil {
		return domain.Job{}, fmt.Errorf("%w: invalid url", domain.ErrValidation)
	}

	parser, ok := s.findParser(rawURL)
	if !ok {
		return domain.Job{}, fmt.Errorf("%w: unsupported url source", domain.ErrValidation)
	}

	now := time.Now().UTC()
	job := domain.Job{
		ID:                 newID("job"),
		SourceName:         parser.Name(),
		SourceURL:          rawURL,
		ModelID:            normalizeModelID(modelID),
		Status:             domain.JobStatusQueued,
		ResultValuationIDs: []string{},
		ItemsTotal:         1,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	if err := s.jobs.SaveJob(ctx, job); err != nil {
		return domain.Job{}, err
	}

	return job, nil
}

func (s *Service) StartURLJob(jobID string, requestID string) {
	go func() {
		_ = s.ProcessURLJob(context.Background(), jobID, requestID)
	}()
}

func (s *Service) ProcessURLJob(ctx context.Context, jobID string, requestID string) error {
	job, err := s.jobs.GetJob(ctx, jobID)
	if err != nil {
		return err
	}

	job.Status = domain.JobStatusProcessing
	job.UpdatedAt = time.Now().UTC()
	if err := s.jobs.UpdateJob(ctx, job); err != nil {
		return err
	}

	result, parserName, err := s.evaluateURL(ctx, job.SourceURL, job.ModelID, requestID, &job.ID)
	if err != nil {
		return s.failJob(ctx, job, err.Error())
	}

	job.Status = domain.JobStatusDone
	job.SourceName = parserName
	job.ValuationID = &result.ID
	job.ResultValuationIDs = []string{result.ID}
	job.ItemsProcessed = 1
	job.ItemsSucceeded = 1
	job.ItemsFailed = 0
	job.ErrorMessage = nil
	job.UpdatedAt = time.Now().UTC()
	return s.jobs.UpdateJob(ctx, job)
}

func (s *Service) SubmitBatch(ctx context.Context, urls []string, modelID string) (domain.Job, error) {
	if len(urls) == 0 {
		return domain.Job{}, fmt.Errorf("%w: urls must not be empty", domain.ErrValidation)
	}

	normalizedURLs := make([]string, 0, len(urls))
	for _, rawURL := range urls {
		trimmed := strings.TrimSpace(rawURL)
		if trimmed == "" {
			return domain.Job{}, fmt.Errorf("%w: batch contains empty url", domain.ErrValidation)
		}
		if _, err := url.ParseRequestURI(trimmed); err != nil {
			return domain.Job{}, fmt.Errorf("%w: invalid url in batch", domain.ErrValidation)
		}
		if _, ok := s.findParser(trimmed); !ok {
			return domain.Job{}, fmt.Errorf("%w: unsupported url source in batch", domain.ErrValidation)
		}
		normalizedURLs = append(normalizedURLs, trimmed)
	}

	now := time.Now().UTC()
	job := domain.Job{
		ID:                 newID("job"),
		SourceName:         domain.SourceNameBatch,
		SourceURL:          strings.Join(normalizedURLs, "\n"),
		ModelID:            normalizeModelID(modelID),
		Status:             domain.JobStatusQueued,
		ResultValuationIDs: []string{},
		ItemsTotal:         len(normalizedURLs),
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	if err := s.jobs.SaveJob(ctx, job); err != nil {
		return domain.Job{}, err
	}

	return job, nil
}

func (s *Service) StartBatchJob(jobID string, requestID string) {
	go func() {
		_ = s.ProcessBatchJob(context.Background(), jobID, requestID)
	}()
}

func (s *Service) ProcessBatchJob(ctx context.Context, jobID string, requestID string) error {
	job, err := s.jobs.GetJob(ctx, jobID)
	if err != nil {
		return err
	}

	urls := splitBatchURLs(job.SourceURL)
	job.Status = domain.JobStatusProcessing
	job.ItemsTotal = len(urls)
	job.ItemsProcessed = 0
	job.ItemsSucceeded = 0
	job.ItemsFailed = 0
	job.ResultValuationIDs = []string{}
	job.ErrorMessage = nil
	job.UpdatedAt = time.Now().UTC()
	if err := s.jobs.UpdateJob(ctx, job); err != nil {
		return err
	}

	failures := make([]string, 0)
	for _, rawURL := range urls {
		result, _, err := s.evaluateURL(ctx, rawURL, job.ModelID, requestID, &job.ID)
		job.ItemsProcessed++
		if err != nil {
			job.ItemsFailed++
			failures = append(failures, fmt.Sprintf("%s: %s", rawURL, err.Error()))
		} else {
			job.ItemsSucceeded++
			job.ResultValuationIDs = append(job.ResultValuationIDs, result.ID)
			if job.ValuationID == nil {
				job.ValuationID = &result.ID
			}
		}
		job.UpdatedAt = time.Now().UTC()
		if err := s.jobs.UpdateJob(ctx, job); err != nil {
			return err
		}
	}

	if job.ItemsSucceeded == 0 {
		job.Status = domain.JobStatusFailed
	} else {
		job.Status = domain.JobStatusDone
	}
	if len(failures) > 0 {
		message := strings.Join(failures, "; ")
		job.ErrorMessage = &message
	}
	job.UpdatedAt = time.Now().UTC()
	return s.jobs.UpdateJob(ctx, job)
}

func (s *Service) GetJob(ctx context.Context, id string) (domain.Job, error) {
	return s.jobs.GetJob(ctx, id)
}

func (s *Service) GetValuation(ctx context.Context, id string) (domain.ValuationResult, error) {
	return s.valuations.GetValuation(ctx, id)
}

func (s *Service) ListModels(ctx context.Context) ([]domain.ModelInfo, error) {
	return s.predictor.ListModels(ctx)
}

func (s *Service) findParser(rawURL string) (Parser, bool) {
	for _, parser := range s.parsers {
		if parser.Supports(rawURL) {
			return parser, true
		}
	}

	return nil, false
}

func (s *Service) failJob(ctx context.Context, job domain.Job, message string) error {
	job.Status = domain.JobStatusFailed
	job.ItemsProcessed = job.ItemsTotal
	job.ItemsFailed = max(job.ItemsFailed, 1)
	job.ErrorMessage = &message
	job.UpdatedAt = time.Now().UTC()
	return s.jobs.UpdateJob(ctx, job)
}

func (s *Service) evaluateURL(
	ctx context.Context,
	rawURL string,
	modelID string,
	requestID string,
	jobID *string,
) (domain.ValuationResult, domain.SourceName, error) {
	parser, ok := s.findParser(rawURL)
	if !ok {
		return domain.ValuationResult{}, "", fmt.Errorf("%w: unsupported parser", domain.ErrValidation)
	}

	property, err := parser.Parse(ctx, rawURL)
	if err != nil {
		return domain.ValuationResult{}, "", err
	}

	property.ID = newID("prop")
	property.SourceName = parser.Name()
	property.CreatedAt = time.Now().UTC()

	if err := domain.ValidatePropertyForValuation(property.ValuationType, property); err != nil {
		return domain.ValuationResult{}, "", err
	}

	if err := s.properties.SaveProperty(ctx, property); err != nil {
		return domain.ValuationResult{}, "", err
	}

	candidatePool, err := s.listings.FindCandidatePool(ctx, property.ValuationType, property, s.candidatePoolLimit)
	if err != nil {
		return domain.ValuationResult{}, "", err
	}

	prediction, err := s.predictor.Predict(ctx, domain.PredictRequest{
		ContractVersion: "1.0",
		ModelID:         normalizeModelID(modelID),
		ValuationType:   property.ValuationType,
		Property:        property,
		Context: domain.PredictContext{
			Source:    parser.Name(),
			JobID:     jobID,
			RequestID: optionalString(requestID),
		},
		CandidatePool: candidatePool,
	})
	if err != nil {
		return domain.ValuationResult{}, "", err
	}

	result := buildValuationResult(property, prediction)
	if err := s.valuations.SaveValuation(ctx, result); err != nil {
		return domain.ValuationResult{}, "", err
	}

	return result, parser.Name(), nil
}

func splitBatchURLs(value string) []string {
	parts := strings.Split(value, "\n")
	urls := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			urls = append(urls, trimmed)
		}
	}
	return urls
}

func max(left int, right int) int {
	if left > right {
		return left
	}
	return right
}

func buildValuationResult(property domain.Property, prediction domain.PredictResponse) domain.ValuationResult {
	marketStatus := domain.ComputeMarketStatus(property.ListingPrice, prediction.P10, prediction.P90)
	priceDiffAbs, priceDiffPct := domain.ComputePriceDiffs(property.ListingPrice, prediction.P50)

	return domain.ValuationResult{
		ID:                   newID("val"),
		PropertyID:           property.ID,
		ValuationType:        property.ValuationType,
		ValuationMethod:      prediction.ValuationMethod,
		ModelID:              prediction.ModelID,
		ModelName:            prediction.ModelName,
		ModelVersion:         prediction.ModelVersion,
		FeatureSchemaVersion: prediction.FeatureSchemaVersion,
		P10:                  prediction.P10,
		P50:                  prediction.P50,
		P90:                  prediction.P90,
		ConfidenceScore:      prediction.ConfidenceScore,
		MarketStatus:         marketStatus,
		PriceDiffAbs:         priceDiffAbs,
		PriceDiffPct:         priceDiffPct,
		Factors:              prediction.Factors,
		Summary:              prediction.Summary,
		Comparables:          prediction.Comparables,
		DataSourceSummary:    prediction.DataSourceSummary,
		CreatedAt:            time.Now().UTC(),
	}
}

func newID(prefix string) string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return prefix + "_" + hex.EncodeToString(buf)
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}

func normalizeModelID(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "comparables_v1"
	}
	return trimmed
}
