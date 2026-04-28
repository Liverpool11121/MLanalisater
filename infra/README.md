# Infrastructure

## Зачем нужен этот блок

`infra/` и `scripts/` отвечают за то, чтобы проект вообще можно было поднять локально и в контейнерах.

Если backend, frontend и ML — это логика продукта, то infrastructure — это упаковка и запуск.

## Что здесь лежит

- `infra/compose/docker-compose.yml` — запуск сервисов в Docker
- `infra/docker/*.Dockerfile` — сборка контейнеров
- `scripts/dev-up.sh` — полный локальный запуск стека
- `scripts/dev-up-lite.ps1` — облегчённый Windows-режим
- `scripts/dev-down-lite.ps1` — остановка lite-режима

## Какие сервисы есть в системе

- `postgres`
- `ml-service`
- `backend`
- `worker`
- `frontend`

## Какой режим запускать

### 1. Полный локальный режим

Используется, когда хочется увидеть весь настоящий MVP-сценарий:

- PostgreSQL
- backend
- отдельный worker
- frontend
- `ml-service`

Основная команда:

```bash
bash scripts/dev-up.sh
```

Скрипт теперь автоматически подхватывает корневой `.env` и `.env.local`, поэтому чаще всего ничего руками экспортировать уже не нужно.

### 2. Lite-режим

Используется, когда нужен быстрый локальный прогон на Windows без полноценного persistent-flow.

Основная команда:

```powershell
powershell -ExecutionPolicy Bypass -File scripts/dev-up-lite.ps1
```

Особенность этого режима:

- backend работает в in-memory
- многие вещи проще дебажить
- для демонстрации это удобно, но это не основной рабочий режим MVP

### 3. Docker Compose

Подходит, когда хочется поднять стек в контейнерах:

```bash
docker compose -f infra/compose/docker-compose.yml up --build
```

`docker-compose.yml` тоже завязан на корневой `.env`, поэтому хост-порты, ключи и часть dev-настроек можно менять в одном месте.

## Порты

В Docker Compose используются:

- `3000` — frontend
- `5432` — postgres
- `8090` — ml-service
- `8081 -> 8080` — backend

То есть внутри контейнера backend слушает `8080`, но наружу пробрасывается как `8081`.

Это удобно, если локальный `8080` уже занят.

## Что делает `dev-up.sh`

Это не просто "запустить несколько процессов". Скрипт:

- проверяет зависимости (`go`, `python`, `npm`, `curl`)
- проверяет, что порты свободны
- при необходимости поднимает `postgres` через Docker
- запускает `ml-service`
- запускает `backend`
- запускает `worker`
- запускает `frontend`
- складывает логи в `.run/logs`

Ключевая идея:

- один скрипт собирает весь локальный стек для разработчика

## Какие переменные важны

### Backend

- `HTTP_ADDR`
- `POSTGRES_DSN`
- `ML_SERVICE_BASE_URL`
- `ML_SERVICE_API_KEY`
- `API_KEY`
- `SEED_DATASET_PATH`

### ML service

- `ML_HTTP_ADDR`
- `ML_INTERNAL_API_KEY`

### Frontend

- `NEXT_PUBLIC_API_BASE_URL`
- `NEXT_PUBLIC_API_KEY`

## Почему это важно

Система специально сделана так, чтобы порты и адреса не были жёстко зашиты в коде. Поэтому можно, например, запустить backend на `8081`, просто переопределив переменную окружения.

## Где смотреть логи

Основная папка:

```text
.run/logs/
```

Там обычно самые полезные файлы:

- `backend.log`
- `worker.log`
- `ml-service.log`
- `frontend.log`

## Что важно на защите

- Проект можно запускать в нескольких режимах.
- Есть полный realistic-flow и есть облегчённый debug-flow.
- Инфраструктура не "магическая": все адреса и связи между сервисами задаются через env.
- Docker Compose уже описывает весь стек как единый набор сервисов.

## Ограничения текущего MVP

- это dev/local infrastructure, а не production deployment
- нет orchestration платформы вроде Kubernetes
- нет отдельного secrets management
- нет полноценной observability-платформы, кроме базовых healthcheck и metrics

## Что читать дальше

- про данные и сиды: `seed/README.md`
- про пользовательский запуск: `run.md`
