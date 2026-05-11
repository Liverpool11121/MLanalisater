package ports

import (
	"context"

	"github.com/mlanalisator/backend/internal/domain"
)

type PropertyRepository interface {
	SaveProperty(ctx context.Context, property domain.Property) error
	GetProperty(ctx context.Context, id string) (domain.Property, error)
}

type ValuationRepository interface {
	SaveValuation(ctx context.Context, valuation domain.ValuationResult) error
	GetValuation(ctx context.Context, id string) (domain.ValuationResult, error)
}

type JobRepository interface {
	SaveJob(ctx context.Context, job domain.Job) error
	UpdateJob(ctx context.Context, job domain.Job) error
	GetJob(ctx context.Context, id string) (domain.Job, error)
	ListJobsByStatus(ctx context.Context, status domain.JobStatus, limit int) ([]domain.Job, error)
}

type MLPredictor interface {
	Predict(ctx context.Context, request domain.PredictRequest) (domain.PredictResponse, error)
	ListModels(ctx context.Context) ([]domain.ModelInfo, error)
}

type MarketListingRepository interface {
	UpsertMarketListings(ctx context.Context, listings []domain.MarketListing) error
	FindCandidatePool(
		ctx context.Context,
		valuationType domain.ValuationType,
		property domain.Property,
		limit int,
	) ([]domain.MarketListing, error)
}
