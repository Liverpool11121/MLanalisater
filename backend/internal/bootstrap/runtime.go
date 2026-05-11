package bootstrap

import (
	"context"
	"log/slog"
	"os"

	"github.com/mlanalisator/backend/internal/adapters/db/postgres"
	"github.com/mlanalisator/backend/internal/adapters/memory"
	"github.com/mlanalisator/backend/internal/adapters/mlclient"
	"github.com/mlanalisator/backend/internal/adapters/parsers/avito"
	"github.com/mlanalisator/backend/internal/adapters/parsers/cian"
	"github.com/mlanalisator/backend/internal/adapters/parsers/sberbankast"
	httpapi "github.com/mlanalisator/backend/internal/api/http"
	"github.com/mlanalisator/backend/internal/application"
	"github.com/mlanalisator/backend/internal/config"
	"github.com/mlanalisator/backend/internal/ports"
)

type Runtime struct {
	Service        *application.Service
	JobRepo        ports.JobRepository
	Metrics        *httpapi.MetricsCollector
	AsyncInProcess bool
}

func BuildRuntime(cfg config.Config, logger *slog.Logger) (*Runtime, error) {
	metrics := httpapi.NewMetricsCollector()

	memoryStore := memory.NewStore()
	var propertyRepo ports.PropertyRepository = memoryStore
	var valuationRepo ports.ValuationRepository = memoryStore
	var jobRepo ports.JobRepository = memoryStore
	var listingRepo ports.MarketListingRepository = memoryStore

	if cfg.PostgresDSN != "" {
		if err := postgres.ApplyMigrations(context.Background(), cfg.PostgresDSN, cfg.PostgresMigrationsDir); err != nil {
			return nil, err
		}

		store, err := postgres.NewStore(cfg.PostgresDSN)
		if err != nil {
			return nil, err
		}
		if err := store.Ping(context.Background()); err != nil {
			return nil, err
		}

		propertyRepo = store
		valuationRepo = store
		jobRepo = store
		listingRepo = store
		logger.Info("using postgres persistence layer")
	} else {
		logger.Warn("POSTGRES_DSN is empty, falling back to in-memory persistence")
	}

	if cfg.SeedImportEnabled {
		if _, err := os.Stat(cfg.SeedDatasetPath); err != nil {
			return nil, err
		}
		if err := ImportSeedDataset(context.Background(), listingRepo, cfg.SeedDatasetPath); err != nil {
			return nil, err
		}
		logger.Info("seed dataset imported", "path", cfg.SeedDatasetPath)
	}

	predictor := mlclient.NewHTTPClient(
		cfg.MLServiceBaseURL,
		cfg.MLServiceAPIKey,
		cfg.MLServiceTimeout,
		cfg.MLServiceMaxRetries,
		cfg.MLCircuitFailureCount,
		cfg.MLCircuitOpenDuration,
	)
	service := application.NewService(
		propertyRepo,
		valuationRepo,
		jobRepo,
		listingRepo,
		predictor,
		[]application.Parser{
			avito.NewParser(),
			cian.NewParser(),
			sberbankast.NewParser(),
		},
		cfg.CandidatePoolLimit,
	)

	return &Runtime{
		Service:        service,
		JobRepo:        jobRepo,
		Metrics:        metrics,
		AsyncInProcess: cfg.AsyncInProcess,
	}, nil
}
