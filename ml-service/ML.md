# ML Report

Дата: 2026-05-03

## Короткий вывод

ML-часть была в состоянии MVP: оценка реально считалась по аналогам (`comparables_engine`), а код model runtime и training scripts были скорее заготовкой. Я перевёл сервис в более честную и расширяемую схему:

```text
PredictorService
  -> tabular artifact model, если есть обученный артефакт
  -> comparables engine, если backend передал достаточно аналогов
  -> hybrid blend: аналоги как главный рыночный сигнал + модель как prior
  -> model-only fallback, если аналогов нет или их слишком мало
```

## Что исправлено

1. Подключён настоящий model runtime к рабочему пути `PredictorService`.
2. Починен `ModelMetadata`: теперь у него есть `artifact_path`, и `model_runtime.py` больше не падает из-за отсутствующего поля.
3. Добавлен обучаемый dependency-light артефакт `tabular_ridge_*_v1.json`.
4. Добавлен training script `scripts/train_tabular_ridge.py`, который учится на CSV с реальными строками, а не на синтетике.
5. Сервис теперь может работать в трёх режимах:
   - `hybrid_tabular_model_plus_comparables_v1`
   - `comparables_engine_v1`, если нет нормального артефакта
   - `<backend>_model_v1`, если аналогов недостаточно
6. Добавлен Pydantic v2-compatible код: `.model_dump()` / `.model_validate()` вместо deprecated `.dict()` / `.parse_obj()` в рабочем пути и тестах.
7. Добавлены тесты на:
   - слишком маленький `candidate_pool`
   - загрузку tabular artifact runtime
   - гибридный путь через `PredictorService`

## Текущие данные

- `seed/new.csv`: 461 820 residential-строк, период примерно 2018-02-19 — 2021-05-01.
- `seed/market_listings.csv`: маленькая demo-база аналогов для локального MVP.
- В `seed/new.csv` нет commercial-строк, поэтому commercial пока остаётся на старом legacy linear fallback или на оценке по аналогам.

## Новый обучаемый артефакт

Скрипт:

```bash
cd ml-service
python scripts/train_tabular_ridge.py --data ../seed/new.csv --out artifacts
```

По умолчанию скрипт ограничивает обучение детерминированной выборкой, чтобы локальный запуск не превращался в долгую задачу. Можно увеличить объём:

```bash
python scripts/train_tabular_ridge.py --data ../seed/new.csv --out artifacts --max-rows-per-type 30000
```

Модель предсказывает не total price напрямую, а `log(price_per_m2)`, затем умножает на площадь объекта. Это устойчивее, чем линейно предсказывать полную стоимость.

Используемые признаки:

- площадь и `log_area_total`
- комнаты
- этаж, этажность, относительный этаж
- latitude / longitude
- состояние
- тип объекта
- район
- коммерческий подтип
- булевые признаки вроде лифта, балкона, парковки, отдельного входа

## Почему всё ещё нужен comparables engine

Для недвижимости модель почти всегда хуже без свежих локальных аналогов. Особенно здесь: большой residential CSV исторический, а demo-аналоги датированы 2026 годом. Поэтому правильная архитектура сейчас — не «модель вместо аналогов», а:

- аналоги дают свежий рыночный anchor;
- модель даёт prior и fallback;
- confidence зависит от плотности и разброса аналогов;
- response возвращает объяснение и список использованных comparables.

## Что осталось сделать дальше

1. Собрать свежий датасет СПБ за последние 6–12 месяцев.
2. Нормализовать районы: сейчас часть строк в `new.csv` без `district`, но с координатами.
3. Добавить geohash/metro-distance/center-distance признаки.
4. Отдельно обучить commercial-модель: текущий `new.csv` содержит только residential.
5. Добавить backtesting по времени: train на прошлом периоде, eval на более позднем.
6. Добавить мониторинг качества после запуска: drift цены за м², доля fallback, разброс аналогов, p50/listing_price error.
7. Подумать о CatBoost/LightGBM как следующей модели, но только после нормального train/eval датасета.

## Проверка после правок

```bash
cd ml-service
python -m unittest discover -s tests -v
```

Текущее состояние: 5 тестов проходят.
