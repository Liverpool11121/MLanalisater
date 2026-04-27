# Запуск MLanalisator

Этот файл описывает рабочие способы запуска проекта `MLanalisator` из корня репозитория.

## Что входит в проект

Поднимаются 5 компонентов:

- `postgres` - база данных на `127.0.0.1:5432`
- `ml-service` - внутренний FastAPI-сервис оценки на `127.0.0.1:8090`
- `backend` - публичный HTTP API на `127.0.0.1:8080`
- `worker` - фоновый обработчик URL- и batch-задач
- `frontend` - веб-интерфейс на `127.0.0.1:3000`

Во всех основных сценариях backend автоматически накатывает миграции из `backend/migrations` и импортирует сид-датасет `seed/market_listings.csv`.

## Рекомендуемый способ: Docker Compose

Это самый простой способ поднять весь стек сразу.

### Что нужно

- Docker Desktop или Docker Engine
- Docker Compose
- свободные порты `3000`, `5432`, `8080`, `8090`

### Запуск

Из корня репозитория:

```bash
docker compose -f infra/compose/docker-compose.yml up --build
```

При первом старте Docker соберет образы для:

- `ml-service`
- `backend`
- `worker`
- `frontend`

И поднимет контейнеры:

- `postgres`
- `ml-service`
- `backend`
- `worker`
- `frontend`

### Что доступно после старта

- Frontend: `http://127.0.0.1:3000`
- Backend healthcheck: `http://127.0.0.1:8081/healthz`
- ML healthcheck: `http://127.0.0.1:8090/healthz`
- Backend metrics: `http://127.0.0.1:8081/metrics`
- ML metrics: `http://127.0.0.1:8090/metrics`

### Остановка

Если запускали в foreground:

```bash
Ctrl+C
```

Если нужно остановить и удалить контейнеры:

```bash
docker compose -f infra/compose/docker-compose.yml down
```

Если нужно удалить еще и volume PostgreSQL:

```bash
docker compose -f infra/compose/docker-compose.yml down -v
```

### Логи

```bash
docker compose -f infra/compose/docker-compose.yml logs -f
```

Или отдельно по сервису:

```bash
docker compose -f infra/compose/docker-compose.yml logs -f backend
docker compose -f infra/compose/docker-compose.yml logs -f worker
docker compose -f infra/compose/docker-compose.yml logs -f ml-service
docker compose -f infra/compose/docker-compose.yml logs -f frontend
```

### Значения по умолчанию в Compose

- `POSTGRES_DSN=postgres://mlanalisator:mlanalisator@postgres:5432/mlanalisator?sslmode=disable`
- `API_KEY=dev-api-key`
- `PUBLIC_AUTH_ENABLED=false`
- `ML_SERVICE_API_KEY=ml-internal-dev-key`
- `ML_INTERNAL_API_KEY=ml-internal-dev-key`
- `SEED_DATASET_PATH=/seed/market_listings.csv`
- backend доступен на хосте через `127.0.0.1:8081`
- frontend собирается с `NEXT_PUBLIC_API_BASE_URL=http://localhost:8081`

### Важное ограничение Docker-режима

В контейнере `backend/worker` не устанавливается Chrome или Edge. Поэтому сценарий `POST /api/v1/valuation/by-url` в Docker лучше подходит для простых HTTP-случаев и тестовых URL. Для реальных Avito/Cian-страниц локальный запуск на Windows обычно надежнее, потому что код умеет делать fallback через локальный браузер.

## Локальный запуск на Windows через Git Bash

В репозитории уже есть готовый скрипт `scripts/dev-up.sh`. Это основной локальный сценарий для разработки.

### Что нужно

- Git Bash
- Go `1.22+`
- Python `3.12+`
- Node.js `22.x` рекомендуется
- npm
- PostgreSQL `16+` локально или Docker для автозапуска только Postgres
- свободные порты `3000`, `5432`, `8080`, `8090`
- установленный Chrome или Edge, если хотите надежнее обрабатывать реальные URL объявлений

Версии взяты из текущих конфигов проекта:

- `backend/go.mod` использует Go `1.22`
- `ml-service/pyproject.toml` требует Python `>=3.12`
- `infra/docker/frontend.Dockerfile` собирает frontend на `node:22-alpine`
- `infra/compose/docker-compose.yml` использует `postgres:16-alpine`

### Подготовка один раз

#### 1. Установить Python-зависимости для ML-сервиса

Из каталога `ml-service`:

```bash
python -m pip install -U pip
python -m pip install -e .
```

Если вы работаете через виртуальное окружение, можно сделать так:

```bash
cd ml-service
python -m venv .venv
source .venv/Scripts/activate
python -m pip install -U pip
python -m pip install -e .
cd ..
```

#### 2. Установить frontend-зависимости

Из каталога `frontend`:

```bash
npm install
```

Скрипт `scripts/dev-up.sh` проверяет наличие `frontend/node_modules`. Если папки нет, он завершится с ошибкой.

### Запуск

Из Git Bash, из корня репозитория:

```bash
bash scripts/dev-up.sh
```

Скрипт делает следующее:

- подготавливает каталог `.run/logs`
- проверяет занятость портов
- пытается поднять только `postgres` через Docker Compose, если Docker доступен
- запускает `ml-service`
- запускает `backend`
- запускает `worker`
- запускает `frontend`
- сохраняет логи в `.run/logs`

### Что откроется

- Frontend: `http://127.0.0.1:3000`
- Backend: `http://127.0.0.1:8080`
- ML service: `http://127.0.0.1:8090`

### Где лежат логи

- `.run/logs/ml-service.log`
- `.run/logs/backend.log`
- `.run/logs/worker.log`
- `.run/logs/frontend.log`

### Остановка

В окне Git Bash:

```bash
Ctrl+C
```

Скрипт сам завершит локальные процессы и попробует остановить `postgres`, если именно он его и стартовал.

### Переменные, которые можно переопределить

Если бинарники стоят не в стандартных местах или нужен другой DSN:

```bash
export GO_BIN="/c/Program Files/Go/bin/go.exe"
export PYTHON_BIN="/c/Path/To/python.exe"
export NPM_BIN="npm"
export DOCKER_BIN="docker"

export POSTGRES_HOST="127.0.0.1"
export POSTGRES_PORT="5432"
export POSTGRES_DB="mlanalisator"
export POSTGRES_USER="mlanalisator"
export POSTGRES_PASSWORD="mlanalisator"
export POSTGRES_DSN="postgres://mlanalisator:mlanalisator@127.0.0.1:5432/mlanalisator?sslmode=disable"

export API_KEY="dev-api-key"
export ML_INTERNAL_API_KEY="ml-internal-dev-key"
export PUBLIC_AUTH_ENABLED="false"
export SEED_DATASET_PATH="$(pwd)/seed/market_listings.csv"
export WORKER_POLL_INTERVAL="500ms"

export LISTING_HTML_BROWSER_PATH="/c/Program Files/Google/Chrome/Application/chrome.exe"
export LISTING_HTML_BROWSER_BUDGET_MS="3500"

bash scripts/dev-up.sh
```

Полезные переменные для URL-парсинга:

- `LISTING_HTML_BROWSER_PATH` - путь к `chrome.exe` или `msedge.exe`
- `LISTING_HTML_BROWSER_BUDGET_MS` - таймаут headless-загрузки страницы
- `LISTING_HTML_FETCH_MODE=auto|http|browser`

По умолчанию код работает в `auto`: сначала пытается скачать HTML напрямую, а при части ошибок переключается на headless browser.

## Ручной запуск по сервисам

Этот режим полезен, если нужно отлаживать каждый сервис отдельно. Ниже пример для PowerShell.

### 1. Поднять PostgreSQL

Самый простой вариант:

```powershell
docker compose -f infra/compose/docker-compose.yml up -d postgres
```

Если PostgreSQL уже установлен локально, можно использовать его, но база и пользователь должны соответствовать DSN:

```text
postgres://mlanalisator:mlanalisator@127.0.0.1:5432/mlanalisator?sslmode=disable
```

### 2. Запустить ML service

В отдельном окне PowerShell:

```powershell
cd .\ml-service
python -m pip install -U pip
python -m pip install -e .
$env:ML_HTTP_ADDR="127.0.0.1:8090"
$env:ML_INTERNAL_API_KEY="ml-internal-dev-key"
python -m uvicorn app.main:app --host 127.0.0.1 --port 8090
```

### 3. Запустить backend API

В отдельном окне PowerShell:

```powershell
cd .\backend
$env:APP_ENV="dev"
$env:HTTP_ADDR="127.0.0.1:8080"
$env:ML_SERVICE_BASE_URL="http://127.0.0.1:8090"
$env:ML_SERVICE_API_KEY="ml-internal-dev-key"
$env:POSTGRES_DSN="postgres://mlanalisator:mlanalisator@127.0.0.1:5432/mlanalisator?sslmode=disable"
$env:API_KEY="dev-api-key"
$env:PUBLIC_AUTH_ENABLED="false"
$env:SEED_DATASET_PATH="../seed/market_listings.csv"
$env:SEED_IMPORT_ENABLED="true"
$env:ASYNC_IN_PROCESS="false"
go run ./cmd/api
```

### 4. Запустить worker

В отдельном окне PowerShell:

```powershell
cd .\backend
$env:APP_ENV="dev"
$env:ML_SERVICE_BASE_URL="http://127.0.0.1:8090"
$env:ML_SERVICE_API_KEY="ml-internal-dev-key"
$env:POSTGRES_DSN="postgres://mlanalisator:mlanalisator@127.0.0.1:5432/mlanalisator?sslmode=disable"
$env:API_KEY="dev-api-key"
$env:PUBLIC_AUTH_ENABLED="false"
$env:SEED_DATASET_PATH="../seed/market_listings.csv"
$env:SEED_IMPORT_ENABLED="true"
$env:WORKER_POLL_INTERVAL="500ms"
$env:LISTING_HTML_BROWSER_BUDGET_MS="3500"
go run ./cmd/worker
```

Если нужен browser fallback для реальных URL:

```powershell
$env:LISTING_HTML_BROWSER_PATH="C:\Program Files\Google\Chrome\Application\chrome.exe"
```

или:

```powershell
$env:LISTING_HTML_BROWSER_PATH="C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"
```

### 5. Запустить frontend

В отдельном окне PowerShell:

```powershell
cd .\frontend
npm install
$env:NEXT_PUBLIC_API_BASE_URL="http://127.0.0.1:8080"
$env:NEXT_PUBLIC_API_KEY="dev-api-key"
npm run dev -- --hostname 127.0.0.1 --port 3000
```

### 6. Открыть интерфейс

```text
http://127.0.0.1:3000
```

## Быстрая проверка после запуска

### Проверить health endpoints

```powershell
curl.exe http://127.0.0.1:8080/healthz
curl.exe http://127.0.0.1:8090/healthz
```

Оба endpoint должны вернуть JSON вида:

```json
{"status":"ok"}
```

### Проверить ручную оценку по payload

Из корня репозитория:

```powershell
curl.exe -X POST http://127.0.0.1:8080/api/v1/valuation/by-payload -H "Content-Type: application/json" -H "X-API-Key: dev-api-key" --data-binary "@contracts/examples/public-by-payload-request.json"
```

Если `PUBLIC_AUTH_ENABLED=false`, заголовок `X-API-Key` не обязателен, но его удобно оставлять для единообразия.

Ожидаемо в ответе придет JSON с полями:

- `valuation_id`
- `p10`
- `p50`
- `p90`
- `market_status`
- `comparables`

### Проверить async URL-оценку

Пример запроса:

```powershell
curl.exe -X POST http://127.0.0.1:8080/api/v1/valuation/by-url -H "Content-Type: application/json" -H "X-API-Key: dev-api-key" -d "{\"url\":\"https://www.avito.ru/...\"}"
```

В ответ придет:

```json
{"job_id":"...","status":"accepted"}
```

Дальше можно опрашивать статус:

```powershell
curl.exe http://127.0.0.1:8080/api/v1/jobs/<job_id>
```

Когда job перейдет в `done`, в ответе появится `valuation_id`. После этого можно забрать результат:

```powershell
curl.exe http://127.0.0.1:8080/api/v1/valuation/<valuation_id>
```

### Проверить batch upload

CSV должен содержать колонку `url`. Пример минимального файла:

```csv
url
https://www.avito.ru/...
https://www.cian.ru/...
```

Загрузка:

```powershell
curl.exe -X POST http://127.0.0.1:8080/api/v1/batch/upload -H "X-API-Key: dev-api-key" -F "file=@batch.csv"
```

## Частые проблемы

### `frontend/node_modules is missing`

Нужно установить зависимости:

```bash
cd frontend
npm install
```

### `go: command not found` или `go` не найден

- установите Go `1.22+`
- добавьте `go` в `PATH`
- либо задайте `GO_BIN` перед `bash scripts/dev-up.sh`

### Backend стартует, но URL-оценка падает

Проверьте:

- что реально запущен `worker`
- что у машины есть доступ в интернет
- что для локального запуска установлен Chrome или Edge
- что, при необходимости, задан `LISTING_HTML_BROWSER_PATH`

Логи для проверки:

- локально: `.run/logs/worker.log`
- в Docker: `docker compose -f infra/compose/docker-compose.yml logs -f worker`

### `postgres is required for this startup mode`

Для `scripts/dev-up.sh` нужен живой PostgreSQL на `127.0.0.1:5432`, если Docker не смог поднять контейнер автоматически. Проверьте:

- запущен ли Docker
- свободен ли порт `5432`
- совпадает ли `POSTGRES_DSN` с реальной базой

### Порты заняты

Освободите порты:

- `3000`
- `5432`
- `8080`
- `8090`

или переопределите переменные окружения перед запуском.

### Frontend не видит backend

Проверьте:

- `NEXT_PUBLIC_API_BASE_URL`
- жив ли `http://127.0.0.1:8080/healthz`
- логи backend
- логи frontend

## Краткая рекомендация по выбору режима

- Нужен просто быстрый подъем всего стека: используйте `docker compose -f infra/compose/docker-compose.yml up --build`
- Нужна локальная разработка на Windows и более надежный разбор реальных URL: используйте `bash scripts/dev-up.sh`
- Нужна точечная отладка одного сервиса: запускайте сервисы вручную по разделу выше
