# ML Report

Дата: 2026-04-28

## Что реализовано сейчас

- `ml-service` — это FastAPI-сервис с ручками `/healthz`, `/metrics`, `/internal/v1/predict`.
- Текущий рабочий путь предсказания: `PredictorService` -> `comparables_engine.predict_from_candidates`.
- На вход сервис получает:
  - нормализованный `property`
  - `candidate_pool` с аналогами, который собирает backend из своей базы
- На выходе сервис возвращает:
  - `p10 / p50 / p90`
  - `confidence_score`
  - `factors`
  - `comparables`
  - `data_source_summary`
- То есть сейчас это скорее `comparables engine`, а не полноценный inference по обученной модели.

## Что реально используется

- В продовом коде используется `comparables_engine_v1`.
- `ModelRegistry` сейчас только проставляет метаданные:
  - `model_name = comparables_<valuation_type>_v1`
  - `model_version`
  - `feature_schema_version`
- Артефакты из `ml-service/artifacts/` и код из `model_runtime.py` в текущий путь предсказания не подключены.

## Датасеты и артефакты

- Реального train/eval-датасета внутри `ml-service` нет.
- Основной рабочий источник аналогов для локального MVP: `seed/market_listings.csv`.
- Этот CSV загружает backend при старте, а затем передаёт аналоги в `ml-service` через `candidate_pool`.
- Размер `seed/market_listings.csv`: 18 строк.
- Состав:
  - `10` residential
  - `8` commercial
- Покрытие сегментов:
  - residential / apartment: `6`
  - residential / studio: `4`
  - commercial / retail: `3`
  - commercial / office: `3`
  - commercial / free_use: `2`
- Покрытие районов:
  - `Primorsky`: `6`
  - `Moskovsky`: `4`
  - `Central`: `5`
  - `Petrogradsky`: `3`

## Что написано, но фактически не доведено до рабочего состояния

- `ml-service/README.md` устарел: там сказано, что сервис использует deterministic stub predictor, но фактически рабочий путь уже на `comparables_engine`.
- В `model_runtime.py` есть отдельная ветка для:
  - `stub`
  - linear JSON artifact
  - CatBoost artifact
- Но этот код сейчас не подключён к `PredictorService`.
- Более того, `build_runtime()` сейчас сломан: обращается к `metadata.artifact_path`, хотя такого поля нет в `ModelMetadata`.
- Training scripts (`train_baseline.py`, `train_catboost.py`) обучаются не на реальном датасете, а на синтетически сгенерированных данных.

## Что исправлять в первую очередь

1. Синхронизировать документацию с реальностью.
   `README.md` и связанные заметки должны прямо говорить, что сейчас сервис работает как `comparables engine`, а не как model inference.

2. Определиться с одной целевой архитектурой.
   Либо оставляем `comparables-first` и вычищаем мёртвый код артефактов, либо реально подключаем `model_runtime.py` и делаем рабочий model pipeline.

3. Починить или удалить мёртвую ветку `model_runtime.py`.
   Сейчас она не только не используется, но и падает при прямом вызове из-за отсутствующего `artifact_path`.

4. Добавить нормальную валидацию `candidate_pool`.
   Сейчас схема допускает пустой список по умолчанию, а ошибка возникает позже в рантайме. Лучше валидировать минимум `3` аналога на входе или иметь явный fallback.

5. Обновить код под Pydantic v2 API.
   Тесты проходят, но есть warnings из-за `parse_obj()` и `.dict()`. Нужно перейти на `model_validate()` и `model_dump()`.

6. Привести зависимости к реальному состоянию.
   В `pyproject.toml` есть только `fastapi`, `pydantic`, `uvicorn`, но training scripts требуют как минимум `numpy`, а CatBoost-ветка ещё и `catboost`.

7. Расширить датасет аналогов.
   `18` строк для MVP-демо хватает, но для устойчивой оценки этого очень мало и покрытие сегментов узкое.

## Практический вывод

- Сейчас ML-часть проекта — это рабочий MVP-сервис оценки по аналогам.
- Это не полноценная ML-система с реальным train/inference pipeline.
- Артефакты и training scripts пока выглядят как задел на будущее, а не как используемая часть продукта.

## Что проверить после правок

- Прогнать `python -m unittest discover -s tests -v`
- Добавить отдельные тесты на:
  - пустой `candidate_pool`
  - `candidate_pool < 3`
  - несовпадение сегмента
  - выбор top-N аналогов
  - fallback / artifact path, если эта ветка останется

## Текущее состояние тестов

- Локально пройдены `3` unit-теста: `OK`
- Есть warnings по deprecated Pydantic API, но падений нет
