# MLanalisator

Сервис оценки рыночной стоимости недвижимости по локальной базе аналогов.

**Стек**: Go (backend + worker) · Python/FastAPI (ml-service) · Next.js (frontend) · PostgreSQL · Docker Compose

---

## Архитектура

```
┌──────────┐     ┌──────────┐     ┌──────────┐
│ Frontend │────▶│ Backend  │────▶│ml-service│
│ :3000    │     │ :8080    │     │ :8090    │
│ Next.js  │     │ Go       │     │ Python   │
└──────────┘     └────┬─────┘     └──────────┘
                      │
                 ┌────▼─────┐    ┌──────────┐
                 │PostgreSQL│◀───│  Worker  │
                 │ :5432    │    │ Go       │
                 └──────────┘    └──────────┘
```

| Сервис | Порт | Технология | Назначение |
|---|---|---|---|
| `frontend` | 3000 | Next.js 15 | Web UI для ручной оценки, URL-flow и batch CSV |
| `backend` | 8080 | Go 1.22 | Публичный REST API, orchestration, валидация |
| `worker` | — | Go 1.22 | Фоновый обработчик async-задач (URL, batch) |
| `ml-service` | 8090 | Python 3.13 / FastAPI | Comparables engine, ML-модели |
| `postgres` | 5432 | PostgreSQL 16 | Персистентность: задания, оценки, properties |

---

## Быстрый старт

### Docker Compose (рекомендуется)

```bash
git clone https://github.com/Liverpool11121/MLanalisater.git
cd MLanalisater
docker compose -f infra/compose/docker-compose.yml up --build -d
```

После старта:

- **Web UI**: http://127.0.0.1:3000
- **Backend API**: http://127.0.0.1:8080/healthz
- **ML Service**: http://127.0.0.1:8090/healthz

### Локальный запуск без Docker (Windows / Git Bash)

```bash
bash scripts/dev-up.sh
```

Скрипт поднимает PostgreSQL (через Docker или локально), ml-service, backend, worker и frontend. Логи пишутся в `.run/logs/`.

---

## API

Аутентификация: заголовок `X-API-Key` (по умолчанию `dev-api-key`).

### Оценка по параметрам (синхронно)

```http
POST /api/v1/valuation/by-payload
Content-Type: application/json
X-API-Key: dev-api-key

{
  "valuation_type": "residential",
  "model_id": "comparables_v1",
  "property": {
    "property_type": "apartment",
    "district": "Primorsky",
    "area_total": 42.5,
    "rooms": 2,
    "floor": 7,
    "floors_total": 16,
    "condition": "renovated",
    "listing_price": 8450000
  }
}
```

**Ответ**: сразу возвращает `valuation_id`, `p10`, `p50`, `p90`, `market_status`, `comparables`, `factors`.

### Оценка по ссылке (асинхронно)

```http
POST /api/v1/valuation/by-url
Content-Type: application/json
X-API-Key: dev-api-key

{"url": "https://www.avito.ru/.../kvartira-studiya_315_m_15_et._7200303525"}
```

**Ответ**: `{"job_id": "...", "status": "accepted"}`. Статус задания: `GET /api/v1/jobs/{job_id}`. Результат: `GET /api/v1/valuation/{valuation_id}`.

### Batch CSV (асинхронно)

```http
POST /api/v1/batch/upload
Content-Type: multipart/form-data
X-API-Key: dev-api-key

file: urls.csv (колонка url)
```

### Модели

```http
GET /api/v1/models
X-API-Key: dev-api-key
```

### Health / Metrics

```http
GET /healthz
GET /metrics
```

---

## Поддерживаемые источники

| Источник | Парсер | Особенности |
|---|---|---|
| **Avito** | `avito/parser.go` | Извлечение из HTML + URL-фолбек (площадь, комнаты, этаж, город/район) |
| **Cian** | `cian/parser.go` | HTML-парсинг |
| **Sberbank-AST** | `sberbankast/parser.go` | HTML-парсинг госзакупок (требуется российский IP) |
| **Ручной ввод** | — | Прямая передача property в API |
| **Batch CSV** | — | Колонка `url`, каждая строка → async-задание |

### Механизм извлечения из URL (Avito)

Когда Avito блокирует прямой доступ (WAF/CAPTCHA), парсер извлекает данные из структуры URL:

- Площадь: `315_m` → 31.5 м² (число в десятых долях, авто-деление на 10)
- Комнаты: `2-k.` → 2
- Этаж: `1421_et` → 14 из 21
- Тип объекта: `studiya` → studio, `kvartira` → apartment
- Город/район: `sankt-peterburg_sestroretsk` → Санкт-Петербург, Сестрорецк

---

## Comparables Engine v1

Метод `comparables_engine_v1` подбирает аналоги из seed-базы (`seed/market_listings.csv`) и рассчитывает:

- **p10 / p50 / p90** — интервал рыночной цены
- **market_status** — `below_market` / `in_market` / `above_market`
- **confidence_score** — надёжность оценки (0–1)
- **comparables** — топ-5 аналогов с `similarity_score` и `adjusted_price`
- **factors** — ключевые факторы влияния (район, площадь, комнаты, состояние)

Алгоритм:
1. Фильтрация по `valuation_type`, `property_type`
2. Расчёт similarity score (площадь, район, этаж, состояние, комнаты)
3. Корректировка цены аналога под параметры объекта
4. Weighted median → p50, empirical quantiles → p10/p90
5. Применение `MARKET_ADJUSTMENT_FACTOR` (env, по умолчанию 1.12)

---

## Переменные окружения

### Backend / Worker

| Переменная | По умолчанию | Описание |
|---|---|---|
| `HTTP_ADDR` | `0.0.0.0:8080` | Адрес API |
| `POSTGRES_DSN` | `postgres://...` | Строка подключения к БД |
| `ML_SERVICE_BASE_URL` | `http://ml-service:8090` | URL ML-сервиса |
| `ML_SERVICE_API_KEY` | `ml-internal-dev-key` | Ключ для ML-сервиса |
| `API_KEY` | `dev-api-key` | Публичный API-ключ |
| `PUBLIC_AUTH_ENABLED` | `false` | Обязательная аутентификация |
| `SEED_DATASET_PATH` | `/seed/market_listings.csv` | Путь к seed-данным |
| `SEED_IMPORT_ENABLED` | `true` | Импорт seed при старте |
| `LISTING_HTML_FETCH_MODE` | `auto` | `auto` / `http` / `browser` |
| `LISTING_HTML_BROWSER_BUDGET_MS` | `5000` | Таймаут headless-браузера |
| `WORKER_POLL_INTERVAL` | `2s` | Интервал опроса заданий |

### ML Service

| Переменная | По умолчанию | Описание |
|---|---|---|
| `ML_HTTP_ADDR` | `0.0.0.0:8090` | Адрес ML-сервиса |
| `ML_INTERNAL_API_KEY` | `ml-internal-dev-key` | Внутренний API-ключ |
| `MARKET_ADJUSTMENT_FACTOR` | `1.0` | Коэффициент рыночной коррекции |

### Frontend

| Переменная | По умолчанию | Описание |
|---|---|---|
| `NEXT_PUBLIC_API_BASE_URL` | `http://localhost:8080` | URL backend API |
| `NEXT_PUBLIC_API_KEY` | `dev-api-key` | API-ключ |

---

## Структура проекта

```
├── backend/                 # Go — API, worker, парсеры
│   ├── cmd/api/             # Точка входа API
│   ├── cmd/worker/          # Точка входа worker
│   ├── internal/
│   │   ├── adapters/        # DB, ML-клиент, парсеры, кэш
│   │   │   └── parsers/
│   │   │       ├── avito/       # Avito HTML + URL-фолбек
│   │   │       ├── cian/        # Cian HTML
│   │   │       ├── sberbankast/ # Sberbank-AST HTML
│   │   │       └── listinghtml/ # Общий HTML-фетчер + экстрактор
│   │   ├── api/http/        # HTTP-роутер, DTO
│   │   ├── application/     # Бизнес-логика
│   │   ├── bootstrap/       # Инициализация, seed
│   │   ├── config/          # Конфигурация
│   │   └── domain/          # Типы, валидация
│   ├── migrations/          # SQL-миграции
│   └── testdata/            # Фикстуры для тестов парсеров
├── ml-service/              # Python — ML-движок
│   ├── app/
│   │   ├── api/             # FastAPI роуты
│   │   ├── services/        # comparables_engine, predictor
│   │   └── schemas/         # Pydantic-модели
│   └── artifacts/           # Обученные модели
├── frontend/                # Next.js — Web UI
│   ├── app/                 # Страницы, глобальные стили
│   ├── features/            # Компоненты (ValuationStudio)
│   ├── widgets/             # Карточки (результат, статус)
│   └── shared/              # API-клиент, типы, форматтеры
├── infra/                   # Docker, мониторинг
│   ├── compose/             # docker-compose.yml
│   └── docker/              # Dockerfile'ы
├── contracts/               # OpenAPI-контракты + примеры
├── seed/                    # Демо-датасет (market_listings.csv)
├── docs/                    # Архитектурные заметки, ADR
└── scripts/                 # dev-up.sh
```

---

## Тестирование

```bash
# Go
cd backend && go test ./...

# Python
cd ml-service && python -m pytest tests/
```

---

## Известные ограничения

- **Sberbank-AST** требует российский IP — без VPN парсер не работает
- **Avito/Cian** могут блокировать Docker-IP (WAF/CAPTCHA) — встроен фолбек на URL-парсинг
- **Seed-датасет** содержит 18 записей (10 residential + 8 commercial) — для прода достаточно расширить
- **Market adjustment factor** требует ручной калибровки под конкретный рынок
- **Chromium** в Docker-образе добавляет ~300MB к размеру контейнера

---

## Лицензия

MIT
