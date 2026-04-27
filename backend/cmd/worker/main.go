package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/mlanalisator/backend/internal/bootstrap"
	"github.com/mlanalisator/backend/internal/config"
	"github.com/mlanalisator/backend/internal/domain"
)

func main() {
	cfg := config.FromEnv()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	runtime, err := bootstrap.BuildRuntime(cfg, logger)
	if err != nil {
		logger.Error("failed to build worker runtime", "error", err)
		os.Exit(1)
	}

	logger.Info("worker started", "env", cfg.AppEnv, "poll_interval", cfg.WorkerPollInterval.String())

	for {
		jobs, err := runtime.JobRepo.ListJobsByStatus(context.Background(), domain.JobStatusQueued, 20)
		if err != nil {
			logger.Error("failed to list queued jobs", "error", err)
			time.Sleep(cfg.WorkerPollInterval)
			continue
		}

		for _, job := range jobs {
			switch job.SourceName {
			case domain.SourceNameBatch:
				if err := runtime.Service.ProcessBatchJob(context.Background(), job.ID, ""); err != nil {
					logger.Error("batch job failed", "job_id", job.ID, "error", err)
				}
			default:
				if err := runtime.Service.ProcessURLJob(context.Background(), job.ID, ""); err != nil {
					logger.Error("url job failed", "job_id", job.ID, "error", err)
				}
			}
		}

		time.Sleep(cfg.WorkerPollInterval)
	}
}
