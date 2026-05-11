# Local Development

## Быстрый старт

```bash
# Docker Compose (все 5 сервисов)
docker compose -f infra/compose/docker-compose.yml up --build -d

# Или через скрипт (Windows Git Bash)
bash scripts/dev-up.sh
```

## Сервисы и порты

| Сервис | Порт | Healthcheck |
|---|---|---|
| `frontend` | 3000 | `GET /` |
| `backend` | 8080 | `GET /healthz` |
| `ml-service` | 8090 | `GET /healthz` |
| `worker` | — | — |
| `postgres` | 5432 | `pg_isready` |

## Переменные окружения

### Backend / Worker

| Переменная | По умолчанию | Описание |
|---|---|---|
| `APP_ENV` | — | `docker` или пусто |
| `HTTP_ADDR` | `0.0.0.0:8080` | Адрес HTTP API |
| `ML_SERVICE_BASE_URL` | `http://ml-service:8090` | Базовый URL ML-сервиса |
| `ML_SERVICE_API_KEY` | `ml-internal-dev-key` | Внутренний API-ключ |
| `POSTGRES_DSN` | `postgres://mlanalisator:mlanalisator@postgres:5432/mlanalisator?sslmode=disable` | Строка подключения |
| `API_KEY` | `dev-api-key` | Ключ для публичного API |
| `PUBLIC_AUTH_ENABLED` | `false` | Требовать API-ключ |
| `SEED_DATASET_PATH` | `/seed/market_listings.csv` | Путь к CSV с аналогами |
| `SEED_IMPORT_ENABLED` | `true` | Импортировать seed при старте |
| `CANDIDATE_POOL_LIMIT` | — | Лимит кандидатов для ML |
| `ASYNC_IN_PROCESS` | `false` | Синхронная обработка URL |
| `WORKER_POLL_INTERVAL` | `2s` | Интервал опроса задач |
| `LISTING_HTML_FETCH_MODE` | `auto` | `auto` / `http` / `browser` |
| `LISTING_HTML_BROWSER_BUDGET_MS` | `5000` | Бюджет времени Chromium |
| `LISTING_HTML_BROWSER_PATH` | auto-detect | Путь к Chrome/Chromium |

### ML Service

| Переменная | По умолчанию | Описание |
|---|---|---|
| `ML_HTTP_ADDR` | `0.0.0.0:8090` | Адрес сервиса |
| `ML_INTERNAL_API_KEY` | `ml-internal-dev-key` | Ключ авторизации |
| `ML_MODEL_VERSION` | `2026-03-27` | Версия модели |
| `ML_FEATURE_SCHEMA_VERSION` | `v1` | Версия схемы признаков |
| `MARKET_ADJUSTMENT_FACTOR` | `1.12` | Рыночный коэффициент |

### Frontend

| Переменная | По умолчанию | Описание |
|---|---|---|
| `NEXT_PUBLIC_API_BASE_URL` | `http://localhost:8080` | URL backend |
| `NEXT_PUBLIC_API_KEY` | `dev-api-key` | API-ключ |

## Модель данных

- PostgreSQL — основное хранилище (задания, оценки, properties, market_listings)
- `seed/market_listings.csv` — импортируется при старте как база аналогов
- Миграции в `backend/migrations/` применяются автоматически

## Жизненный цикл запроса

### Синхронный (by-payload)

1. Frontend → `POST /api/v1/valuation/by-payload`
2. Backend валидирует property, запрашивает candidate_pool из БД
3. Backend → `POST ml-service/internal/v1/predict`
4. ML подбирает аналоги, считает p10/p50/p90
5. Ответ возвращается сразу

### Асинхронный (by-url / batch)

1. Frontend → `POST /api/v1/valuation/by-url`
2. Backend создаёт job (status=queued)
3. Worker забирает job (status=processing)
4. Worker запускает парсер (Avito/Cian/Sberbank-AST) → получает property
5. Worker → `POST ml-service/internal/v1/predict`
6. Worker сохраняет valuation, обновляет job (status=done)
7. Frontend polling: `GET /api/v1/jobs/{job_id}` → `GET /api/v1/valuation/{id}`

## Защита от блокировок (WAF/CAPTCHA)

При получении пустого HTML или WAF-страницы от источника:
- **Avito**: фолбек на извлечение данных из URL (площадь, комнаты, этаж, район)
- **Cian / Sberbank-AST**: ошибка парсинга, задание падает

Режим `LISTING_HTML_FETCH_MODE`:
- `auto`: HTTP → browser → empty (graceful)
- `http`: только HTTP
- `browser`: только headless Chromium

## MVP acceptance criteria

Локальное окружение считается рабочим когда:

1. `POST /api/v1/valuation/by-payload` возвращает оценку с comparables
2. `POST /api/v1/valuation/by-url` создаёт задание и worker завершает его
3. `POST /api/v1/batch/upload` принимает CSV и сохраняет multiple results
4. Frontend показывает интервал цены, market status, факторы и аналоги
