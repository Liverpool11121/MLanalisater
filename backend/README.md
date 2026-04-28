# Backend

## Зачем нужен этот блок

`backend/` — это управляющий центр проекта. Он не считает цену сам, а делает всё вокруг оценки:

- принимает публичные HTTP-запросы
- валидирует входные данные
- сохраняет объекты, оценки и фоновые задания
- подбирает пул аналогов из локальной базы
- вызывает `ml-service`
- возвращает готовый результат во frontend

Если говорить простыми словами, backend — это "дирижёр". Он координирует все остальные части системы.

## Технологии

- `Go 1.22`
- стандартный `net/http` вместо тяжёлого веб-фреймворка
- `slog` для логирования
- PostgreSQL как основное хранилище
- in-memory store как упрощённый режим для локальной отладки

## Из чего он состоит

- `cmd/api` — входная точка публичного HTTP API
- `cmd/worker` — отдельный процесс, который забирает фоновые задания
- `internal/api/http` — роуты, DTO и HTTP-обвязка
- `internal/application` — бизнес-логика
- `internal/domain` — основные типы и правила валидации
- `internal/adapters` — интеграции с PostgreSQL, ML-сервисом, парсерами и т.д.
- `internal/bootstrap` — сборка runtime из конфигурации

## Главная идея архитектуры

В коде проект разделён на слои:

1. `domain`
   Здесь лежат сущности проекта: объект недвижимости, аналог, оценка, задание.

2. `application`
   Здесь лежит сценарий: "что делать, когда пришёл запрос на оценку".

3. `adapters`
   Здесь лежит работа с внешним миром: БД, ML-сервис, HTML-страницы, память.

4. `api/http`
   Это слой, который переводит HTTP-запрос в вызов сервиса.

Такое разделение полезно на защите, потому что легко объяснить, где "правила предметной области", а где "техническая обвязка".

## Ключевые сценарии

### 1. Оценка по ручному payload

Пользователь заполняет форму во frontend, backend:

- принимает `POST /api/v1/valuation/by-payload`
- валидирует объект
- сохраняет объект
- ищет аналоги
- отправляет `property + candidate_pool` в `ml-service`
- получает интервал `p10 / p50 / p90`
- добавляет `market_status`, `price_diff_abs`, `price_diff_pct`
- сохраняет готовый `valuation_result`

Ключевой фрагмент:

```go
candidatePool, err := s.listings.FindCandidatePool(ctx, valuationType, property, s.candidatePoolLimit)

prediction, err := s.predictor.Predict(ctx, domain.PredictRequest{
    ContractVersion: "1.0",
    ValuationType:   valuationType,
    Property:        property,
    Context: domain.PredictContext{
        Source:    domain.SourceNameManual,
        RequestID: optionalString(requestID),
    },
    CandidatePool: candidatePool,
})
```

Смысл `candidate_pool`: это набор похожих объявлений, по которым ML-сервис строит интервал цены.

### 2. Оценка по URL

Пользователь отправляет ссылку на Avito или Cian. Backend:

- принимает `POST /api/v1/valuation/by-url`
- не делает оценку сразу
- создаёт `job` со статусом `queued`
- потом `worker` или in-process режим запускает фактическую обработку

Это называется `async flow`, то есть асинхронный сценарий. Асинхронный — значит пользователь не ждёт, пока вся цепочка выполнится прямо в одном HTTP-запросе.

### 3. Batch CSV

Пользователь загружает CSV с колонкой `url`. Backend:

- разбирает CSV
- создаёт одно задание на несколько URL
- по очереди обрабатывает каждый URL
- сохраняет несколько `valuation_id`

## Как backend поднимается

Runtime собирается в `bootstrap.BuildRuntime`.

```go
if cfg.PostgresDSN != "" {
    if err := postgres.ApplyMigrations(...); err != nil {
        return nil, err
    }
    store, err := postgres.NewStore(cfg.PostgresDSN)
    ...
    propertyRepo = store
    valuationRepo = store
    jobRepo = store
    listingRepo = store
} else {
    logger.Warn("POSTGRES_DSN is empty, falling back to in-memory persistence")
}
```

Это важная особенность реализации:

- если `POSTGRES_DSN` задан, backend работает как "нормальный" MVP с PostgreSQL
- если `POSTGRES_DSN` пустой, backend падает не сразу, а уходит в память

Такой режим особенно полезен для `dev-up-lite.ps1`.

## Важные сущности

Основные доменные типы лежат в `internal/domain/types.go`.

- `Property` — объект, который нужно оценить
- `MarketListing` — объявление-аналог из локальной базы
- `PredictRequest` — запрос в `ml-service`
- `PredictResponse` — ответ от `ml-service`
- `ValuationResult` — итог оценки, который видит frontend
- `Job` — фоновое задание

Это хороший файл для человека, который хочет быстро понять "какими словами думает система".

## Как работает HTTP слой

`internal/api/http/router.go` — это единая точка маршрутизации. Backend использует не внешний роутер, а обычный `ServeHTTP`.

```go
switch {
case request.Method == http.MethodPost && request.URL.Path == "/api/v1/valuation/by-payload":
    h.evaluateByPayload(statusWriter, request)
case request.Method == http.MethodPost && request.URL.Path == "/api/v1/valuation/by-url":
    h.evaluateByURL(statusWriter, request)
case request.Method == http.MethodPost && request.URL.Path == "/api/v1/batch/upload":
    h.uploadBatch(statusWriter, request)
}
```

Что здесь важно:

- есть `X-Request-ID`
- есть CORS
- есть API key защита
- есть Prometheus-метрики
- есть единый формат ошибок

## Как backend выбирает аналоги

Подбор аналогов делается не в `ml-service`, а до вызова ML-сервиса.

В PostgreSQL-адаптере это выглядит так:

```go
conditions := []string{
    fmt.Sprintf("valuation_type = %s", sqlString(string(valuationType))),
    "listing_price IS NOT NULL",
}

if valuationType == domain.ValuationTypeResidential && property.PropertyType != nil {
    conditions = append(conditions, fmt.Sprintf("(property_type = %s OR property_type IS NULL)", sqlNullableString(property.PropertyType)))
}
if property.AreaTotal != nil {
    orderBy = append(orderBy, fmt.Sprintf("ABS(COALESCE(area_total, %f) - %f)", *property.AreaTotal, *property.AreaTotal))
}
```

По-человечески:

- берём тот же сегмент
- стараемся оставить тот же тип объекта
- потом сортируем по близости района, площади, комнатности, этажу
- ограничиваем выбор `limit`

То есть ML-сервис уже получает не "всю базу объявлений", а заранее отфильтрованный пул.

## Как backend общается с ML-сервисом

Для этого есть адаптер `internal/adapters/mlclient/http.go`.

Он:

- собирает JSON
- делает `POST` в `/internal/v1/predict`
- прокидывает `X-Internal-API-Key`
- умеет ретраи
- умеет circuit breaker

`circuit breaker` — это защитный механизм: если внешний сервис много раз падает подряд, мы временно перестаём слать в него запросы, чтобы не усугублять проблему.

## Хранение данных

Есть два режима.

### In-memory store

`internal/adapters/memory/store.go`

Подходит для:

- быстрых локальных прогонов
- lite-режима
- простых smoke-тестов

Плюсы:

- не нужен Postgres
- быстро стартует

Минусы:

- всё теряется после остановки процесса
- нельзя нормально проверить worker/MVP persistence

### PostgreSQL store

`internal/adapters/db/postgres/store.go`

Подходит для:

- основного локального режима
- batch/job-сценариев
- сохранения истории оценок

Особенность реализации: записи `factors` и `comparables` хранятся как JSON.

Это удобно для MVP, потому что:

- не нужно распиливать их на много таблиц
- структура ответа ML-сервиса сохраняется почти напрямую

## Валидация

Базовые правила лежат в `internal/domain/validation.go`.

Например:

```go
if property.AreaTotal == nil || *property.AreaTotal <= 0 {
    return fmt.Errorf("%w: area_total is required and must be positive", ErrValidation)
}
```

Также объект обязан иметь хотя бы одну форму локации:

- `district`
- или `address`
- или `latitude/longitude`

Это важно, потому что без локации подбор аналогов теряет смысл.

## Что особенно важно на защите

- Backend не "угадывает цену". Он управляет сценарием оценки.
- Подбор аналогов начинается в backend, а не в `ml-service`.
- В проекте есть два режима фоновой обработки:
  - отдельный `worker`
  - `asyncInProcess` для упрощённого локального режима
- API, jobs, persistence и orchestration живут именно здесь.

## Что можно честно назвать ограничениями MVP

- роутинг сделан вручную, без внешнего фреймворка
- SQL собирается строками, а не через ORM или query builder
- распределённой очереди пока нет
- сложной авторизации пока нет
- часть логики опирается на seed dataset и локальные аналоги

## Что читать дальше

- если нужно понять URL-flow: `backend/internal/adapters/parsers/README.md`
- если нужно понять оценку: `ml-service/README.md`
- если нужно понять пользовательский путь: `frontend/README.md`
