package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	AppEnv                string
	HTTPAddr              string
	MLServiceBaseURL      string
	PostgresDSN           string
	RedisAddr             string
	APIKey                string
	PublicAuthEnabled     bool
	MLServiceAPIKey       string
	MLServiceTimeout      time.Duration
	MLServiceMaxRetries   int
	MLCircuitFailureCount int
	MLCircuitOpenDuration time.Duration
	PostgresMigrationsDir string
	SeedDatasetPath       string
	SeedImportEnabled     bool
	CandidatePoolLimit    int
	AsyncInProcess        bool
	WorkerPollInterval    time.Duration
}

func FromEnv() Config {
	return Config{
		AppEnv:                getEnv("APP_ENV", "dev"),
		HTTPAddr:              getEnv("HTTP_ADDR", ":8080"),
		MLServiceBaseURL:      getEnv("ML_SERVICE_BASE_URL", "http://localhost:8090"),
		PostgresDSN:           getEnv("POSTGRES_DSN", ""),
		RedisAddr:             getEnv("REDIS_ADDR", "localhost:6379"),
		APIKey:                getEnv("API_KEY", "dev-api-key"),
		PublicAuthEnabled:     getEnvBool("PUBLIC_AUTH_ENABLED", false),
		MLServiceAPIKey:       getEnv("ML_SERVICE_API_KEY", "ml-internal-dev-key"),
		MLServiceTimeout:      getEnvDuration("ML_SERVICE_TIMEOUT", 3*time.Second),
		MLServiceMaxRetries:   getEnvInt("ML_SERVICE_MAX_RETRIES", 3),
		MLCircuitFailureCount: getEnvInt("ML_CIRCUIT_FAILURE_COUNT", 3),
		MLCircuitOpenDuration: getEnvDuration("ML_CIRCUIT_OPEN_DURATION", 30*time.Second),
		PostgresMigrationsDir: getEnv("POSTGRES_MIGRATIONS_DIR", "migrations"),
		SeedDatasetPath:       getEnv("SEED_DATASET_PATH", "../seed/market_listings.csv"),
		SeedImportEnabled:     getEnvBool("SEED_IMPORT_ENABLED", true),
		CandidatePoolLimit:    getEnvInt("CANDIDATE_POOL_LIMIT", 25),
		AsyncInProcess:        getEnvBool("ASYNC_IN_PROCESS", false),
		WorkerPollInterval:    getEnvDuration("WORKER_POLL_INTERVAL", 500*time.Millisecond),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}

	return fallback
}

func getEnvBool(key string, fallback bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	switch value {
	case "1", "true", "TRUE", "True", "yes", "YES":
		return true
	case "0", "false", "FALSE", "False", "no", "NO":
		return false
	default:
		return fallback
	}
}

func getEnvInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}

	return parsed
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}

	parsed, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}

	return parsed
}
