# Local Development Notes

## Services

- `backend` - public HTTP API on `:8080`
- `worker` - background runner for queued URL and batch jobs
- `ml-service` - internal ML API on `:8090`
- `postgres` - database on `:5432`
- `frontend` - demo UI on `:3000`

## Primary environment variables

### Backend / Worker

- `APP_ENV`
- `HTTP_ADDR`
- `ML_SERVICE_BASE_URL`
- `ML_SERVICE_API_KEY`
- `POSTGRES_DSN`
- `API_KEY`
- `PUBLIC_AUTH_ENABLED`
- `SEED_DATASET_PATH`
- `SEED_IMPORT_ENABLED`
- `CANDIDATE_POOL_LIMIT`
- `ASYNC_IN_PROCESS`
- `WORKER_POLL_INTERVAL`

### ML service

- `ML_HTTP_ADDR`
- `ML_INTERNAL_API_KEY`
- `ML_MODEL_VERSION`
- `ML_FEATURE_SCHEMA_VERSION`

### Frontend

- `NEXT_PUBLIC_API_BASE_URL`
- `NEXT_PUBLIC_API_KEY`

## Runtime model

- PostgreSQL is the primary persistence layer for MVP.
- `seed/market_listings.csv` is imported on startup and used as the comparables base.
- `backend` creates jobs and stores valuations.
- `worker` polls queued jobs and processes URL / batch scenarios.
- `ml-service` receives normalized property data plus `candidate_pool[]` and returns interval valuation.

## MVP acceptance path

The local setup is considered healthy when:

1. `POST /api/v1/valuation/by-payload` returns valuation with comparables.
2. `POST /api/v1/valuation/by-url` creates a queued job and `worker` completes it.
3. `POST /api/v1/batch/upload` accepts CSV with `url` column and stores multiple results.
4. Frontend shows interval, market status, factors and selected comparables.
