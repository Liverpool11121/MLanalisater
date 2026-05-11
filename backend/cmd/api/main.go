package main

import (
	"log/slog"
	"net/http"
	"os"

	httpapi "github.com/mlanalisator/backend/internal/api/http"
	"github.com/mlanalisator/backend/internal/bootstrap"
	"github.com/mlanalisator/backend/internal/config"
)

func main() {
	cfg := config.FromEnv()
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	runtime, err := bootstrap.BuildRuntime(cfg, logger)
	if err != nil {
		logger.Error("failed to build runtime", "error", err)
		os.Exit(1)
	}

	server := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: httpapi.NewRouter(
			runtime.Service,
			logger,
			httpapi.NewRequestIDGenerator(),
			runtime.Metrics,
			cfg.APIKey,
			cfg.PublicAuthEnabled,
			runtime.AsyncInProcess,
		),
	}

	logger.Info("starting api server", "addr", cfg.HTTPAddr)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
