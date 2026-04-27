# Plan

## Цель

Собрать MVP-сервис оценки недвижимости с архитектурой:

- `backend` на Go;
- `ml-service` на Python;
- `frontend` как demo UI;
- общий каталог контрактов и инфраструктуры, чтобы backend, ML и frontend можно было вести независимо.

## Базовые архитектурные решения

- Публичный API, парсинг URL, orchestration, jobs, persistence и auth живут только в `backend`.
- Обучение моделей, feature engineering, inference и explainability живут только в `ml-service`.
- Между `backend` и `ml-service` есть отдельный versioned контракт в `contracts/ml-internal-api`.
- `frontend` ходит только в публичный backend API и не знает о внутреннем ML API.
- Источник истины по бизнес-сущностям и статусам задач — `backend`.
- Источник истины по версиям моделей и feature schema — `ml-service`.

## Целевая структура репозитория

```text
mlanalisator/
  backend/
    cmd/
      api/
      worker/
    internal/
      api/
      application/
      domain/
      ports/
      adapters/
        cache/
        db/
        geo/
        mlclient/
        parsers/
          avito/
          cian/
        queue/
      config/
    migrations/
    tests/
    go.mod

  ml-service/
    app/
      api/
      schemas/
      services/
      feature_pipeline/
      explain/
      model_registry/
    training/
      common/
      residential/
      commercial/
    tests/
    pyproject.toml

  frontend/
    app/
    features/
    widgets/
    shared/

  contracts/
    public-api/
    ml-internal-api/
    examples/

  infra/
    compose/
    docker/
    nginx/
    monitoring/

  docs/
    architecture/
    adr/
```

## Границы ответственности по папкам

### `backend/`

- `cmd/api` — запуск HTTP API.
- `cmd/worker` — запуск фоновых jobs.
- `internal/api` — handlers, middleware, DTO, роутинг.
- `internal/application` — use cases: by-url, by-payload, batch, job status, valuation result.
- `internal/domain` — сущности и правила без привязки к инфраструктуре.
- `internal/ports` — интерфейсы репозиториев, парсеров, очереди, ML-клиента.
- `internal/adapters/parsers` — отдельные адаптеры `avito` и `cian`.
- `internal/adapters/mlclient` — клиент внутреннего Python ML API.
- `internal/adapters/db` — PostgreSQL.
- `internal/adapters/cache` — Redis.
- `internal/adapters/queue` — очереди и фоновые задачи.
- `internal/adapters/geo` — геокодинг и enrichment.

### `ml-service/`

- `app/api` — внутренний HTTP API для предсказаний.
- `app/schemas` — request/response схемы ML API.
- `app/services` — orchestration инференса.
- `app/feature_pipeline` — model-specific feature engineering.
- `app/explain` — SHAP и сборка факторов влияния.
- `app/model_registry` — загрузка активных артефактов и версий.
- `training/` — обучение и эксперименты отдельно от runtime-кода.

### `contracts/`

- `public-api` — публичный backend API.
- `ml-internal-api` — внутренний контракт backend <-> ml-service.
- `examples` — эталонные примеры payload/response/error.

### `frontend/`

- `app` — страницы и маршруты.
- `features` — пользовательские сценарии.
- `widgets` — составные UI-блоки результата.
- `shared` — общие UI/util/api helpers.

### `infra/`

- `compose` — локальный стек.
- `docker` — Dockerfile для каждого компонента.
- `nginx` — reverse proxy для demo.
- `monitoring` — метрики и dashboards.

## Принцип независимой разработки

- Backend-команда работает только в `backend/` и `contracts/public-api`.
- ML-команда работает только в `ml-service/` и `contracts/ml-internal-api`.
- Frontend-команда работает только в `frontend/` и читает `contracts/public-api`.
- Изменения в контрактах делаются сначала в `contracts/`, потом адаптируются потребители.
- Нельзя дублировать схемы вручную в нескольких местах без источника истины в `contracts/`.

## Порядок реализации

### Этап 1. Зафиксировать контракты и сущности

- Описать публичные backend endpoints.
- Описать внутренний ML endpoint `POST /internal/v1/predict`.
- Зафиксировать коды ошибок, статусы jobs и минимально обязательные поля.
- Зафиксировать версии сущностей `Property`, `Job`, `ValuationResult`, `ModelVersion`.

### Этап 2. Поднять каркас `backend/`

- Инициализировать Go-модуль.
- Поднять `cmd/api` и `cmd/worker`.
- Добавить config, logger, health/readiness endpoints.
- Подготовить routing, middleware, базовый error handling.

### Этап 3. Сделать persistence и jobs

- Спроектировать PostgreSQL-схему.
- Добавить миграции.
- Реализовать репозитории для jobs, properties, valuations, model metadata cache.
- Подключить Redis и очередь фоновых задач.

### Этап 4. Реализовать публичные сценарии backend

- `POST /api/v1/valuation/by-payload`
- `POST /api/v1/valuation/by-url`
- `GET /api/v1/jobs/{job_id}`
- `GET /api/v1/valuation/{valuation_id}`
- `POST /api/v1/batch`

### Этап 5. Реализовать парсеры

- Выделить общий parser contract.
- Реализовать `avito` adapter.
- Реализовать `cian` adapter.
- Добавить fixture-based tests и fallback на частично заполненные данные.

### Этап 6. Поднять каркас `ml-service/`

- Инициализировать Python service.
- Поднять внутренний endpoint предсказания.
- Добавить загрузку активной модели по `valuation_type`.
- Добавить versioned response: `model_version`, `feature_schema_version`.

### Этап 7. Реализовать inference и explainability

- Residential pipeline.
- Commercial pipeline.
- Возврат `p10 / p50 / p90`.
- Возврат confidence score.
- Возврат факторов влияния и summary.

### Этап 8. Сшить backend и ml-service

- Реализовать `mlclient` в Go.
- Добавить timeout, retry и понятную обработку ошибок.
- Пробросить `trace_id` и `job_id`.
- Покрыть интеграцию contract tests.

### Этап 9. Реализовать аналоги и итоговый result view

- Определить стратегию similarity.
- Добавить сервис подбора аналогов.
- Собирать финальный valuation response в backend.

### Этап 10. Поднять `frontend/`

- Форма по URL.
- Форма ручного ввода.
- Экран статуса jobs.
- Экран результата с p10/p50/p90, факторами и аналогами.
- Batch upload screen.

### Этап 11. Локальный запуск и наблюдаемость

- Docker Compose для всех компонентов.
- Локальные env-файлы и bootstrap.
- Метрики, basic dashboards, healthchecks.

## Что можно делать параллельно

- `backend` и `ml-service` можно разрабатывать параллельно после фиксации `contracts/ml-internal-api`.
- `frontend` можно вести параллельно после фиксации `contracts/public-api`.
- `parsers` можно вести независимо от `ml-service`.
- `infra` можно собирать параллельно после появления Dockerfile и health endpoints.

## Критерий готовности MVP

- Ручной payload проходит полный цикл через backend и ml-service.
- URL-сценарий работает асинхронно через job pipeline.
- Есть два типа оценки: `residential` и `commercial`.
- Возвращаются `p10 / p50 / p90`, market status, factors и аналоги.
- Есть локальный запуск через compose.
- Есть базовые unit, integration и contract tests.
