# Contracts

## Зачем нужен этот блок

`contracts/` — это папка с формальными соглашениями между частями системы.

Проще говоря, здесь описано:

- что frontend отправляет в backend
- что backend возвращает frontend
- что backend отправляет в `ml-service`
- что `ml-service` возвращает backend

Такие документы особенно важны для командной работы. Они позволяют обсуждать интеграцию не "на словах", а через конкретную схему данных.

## Что здесь лежит

- `public-api/openapi.yaml` — публичный API для frontend и внешнего клиента
- `ml-internal-api/openapi.yaml` — внутренний API между backend и `ml-service`
- `examples/` — примеры запросов и ответов

## Что такое OpenAPI

`OpenAPI` — это стандарт текстового описания HTTP API.

Он нужен, чтобы:

- согласовать структуру запросов и ответов
- понимать обязательные поля
- не спорить, где какое имя параметра
- при желании потом генерировать документацию и SDK

## Публичный API

Главные ручки описаны в `public-api/openapi.yaml`:

- `POST /api/v1/valuation/by-payload`
- `POST /api/v1/valuation/by-url`
- `POST /api/v1/batch`
- `POST /api/v1/batch/upload`
- `GET /api/v1/jobs/{job_id}`
- `GET /api/v1/valuation/{valuation_id}`

По сути это внешний контур системы.

## Внутренний ML API

Главная ручка описана в `ml-internal-api/openapi.yaml`:

```yaml
/internal/v1/predict:
  post:
    summary: Build valuation interval from normalized property data and candidate pool
```

Это важный момент архитектуры:

- frontend никогда не ходит прямо в `ml-service`
- `ml-service` не открывается как пользовательский сервис
- между backend и ML есть отдельный внутренний контракт

## Почему это полезно

Такое разделение защищает систему от смешения ответственности:

- frontend знает только публичный backend API
- backend знает публичный API и внутренний ML API
- `ml-service` знает только свой внутренний контракт

## Примеры

В `examples/` лежат готовые JSON-файлы.

Они полезны в трёх случаях:

- быстро проверить ручку через `curl`
- объяснить на защите форму данных
- сравнить фактический ответ системы с ожидаемым контрактом

Особенно полезны:

- `public-by-payload-request.json`
- `public-by-payload-response.json`
- `ml-predict-request.json`
- `ml-predict-response.json`

## Как контракты связаны с кодом

### Backend

Публичные DTO лежат в:

```text
backend/internal/api/http/dto.go
```

### ML service

Внутренние Pydantic-схемы лежат в:

```text
ml-service/app/schemas/predict.py
```

То есть `contracts/` — это "бумажная версия" того, что фактически реализовано кодом.

## Что важно на защите

- Контракты отделены от реализации.
- Есть разделение на public API и internal ML API.
- Примеры в `examples/` позволяют не только читать схему, но и видеть реальные payload.

## Ограничения и честные замечания

- OpenAPI полезен только если он синхронизирован с кодом.
- Если контракт меняется, примеры тоже надо обновлять.
- В MVP контракт уже достаточно подробный, но ещё не покрывает все возможные ошибки и edge-cases так глубоко, как в большой production-системе.

## Что читать дальше

- про публичные сценарии и orchestration: `backend/README.md`
- про внутренний расчёт: `ml-service/README.md`
