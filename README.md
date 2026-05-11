# MLanalisator

Monorepo рабочего MVP для оценки недвижимости по локальной базе аналогов.

## Состав репозитория

- `backend/` - Go API, orchestration, парсеры, jobs, PostgreSQL persistence
- `ml-service/` - Python FastAPI service с `comparables_engine_v1`
- `frontend/` - web UI для ручной оценки, URL-flow и batch CSV
- `contracts/` - public/internal OpenAPI contracts и example payloads
- `infra/` - Dockerfiles и `docker-compose`
- `seed/` - demo dataset для локального запуска
- `docs/` - архитектурные заметки

## Что уже реализовано

- ручная оценка через `POST /api/v1/valuation/by-payload`
- async URL-оценка через Avito/Cian parsers
- batch upload через `POST /api/v1/batch/upload`
- worker на PostgreSQL jobs
- подбор аналогов из `market_listings`
- `p10 / p50 / p90`, `market_status`, factors, comparables
- `healthz`, `metrics`, API key auth

## Локальный запуск на Windows через Git Bash

```bash
cd /c/Users/admin/MLanalisator
bash scripts/dev-up.sh
```

Скрипт:

- использует PostgreSQL по умолчанию:
  `postgres://mlanalisator:mlanalisator@127.0.0.1:5432/mlanalisator?sslmode=disable`
- при наличии Docker пытается поднять `postgres` из `infra/compose/docker-compose.yml`
- поднимает `ml-service`, `backend`, `worker`, `frontend`
- пишет логи в `.run/logs`

После старта доступны:

- `http://127.0.0.1:3000`
- `http://127.0.0.1:8080/healthz`
- `http://127.0.0.1:8090/healthz`

## Docker Compose

```bash
docker compose -f infra/compose/docker-compose.yml up --build
```

Поднимаются:

- `postgres`
- `ml-service`
- `backend`
- `worker`
- `frontend`
