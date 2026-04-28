# Seed Dataset

## Что это за папка

`seed/` хранит демонстрационный датасет аналогов:

```text
market_listings.csv
```

Это не train dataset для обучения модели. Это локальная рыночная база объявлений, из которой backend подбирает аналоги для оценки.

## Зачем он нужен

Без этого CSV проект не смог бы показывать главный MVP-сценарий:

- взять объект
- подобрать похожие объявления
- передать их в `ml-service`
- получить интервал цены

То есть этот файл — топливо для `comparables_engine`.

## Как он используется

При старте backend читает файл и импортирует его в хранилище:

```go
if cfg.SeedImportEnabled {
    if err := ImportSeedDataset(context.Background(), listingRepo, cfg.SeedDatasetPath); err != nil {
        return nil, err
    }
}
```

После этого:

- в lite-режиме записи лежат в памяти
- в полном режиме записи попадают в PostgreSQL

## Формат CSV

Ключевые колонки:

- `listing_id`
- `valuation_type`
- `source_name`
- `source_url`
- `property_type`
- `commercial_subtype`
- `district`
- `area_total`
- `rooms`
- `floor`
- `floors_total`
- `condition`
- `listing_price`
- `observed_at`

Минимально обязательные поля для импорта проверяются в коде:

```go
required := []string{
    "listing_id", "valuation_type", "source_name", "listing_price", "observed_at",
}
```

## Что внутри сейчас

Текущее покрытие небольшое и демонстрационное:

- всего `18` строк
- `10` жилых объектов
- `8` коммерческих объектов

Сегменты:

- residential / apartment
- residential / studio
- commercial / retail
- commercial / office
- commercial / free_use

Это нормально для MVP и демо, но мало для серьёзной рыночной оценки.

## Почему это не train dataset

Важно не путать две сущности:

### Seed dataset

- нужен для подбора аналогов
- используется во время оценки
- читает его backend

### Train dataset

- нужен для обучения модели
- должен содержать отдельную историю примеров и целевых значений
- в текущем проекте в явном рабочем виде отсутствует

## На что влияет качество seed-данных

От этого файла напрямую зависит качество:

- `candidate_pool`
- интервала `p10 / p50 / p90`
- объясняющих факторов

Если аналогов мало или они плохо покрывают сегменты, результат станет менее устойчивым.

## Как расширять файл правильно

- не смешивать жилую и коммерческую логику
- держать единые значения `valuation_type`
- аккуратно заполнять `property_type` и `commercial_subtype`
- следить за корректным `observed_at`
- не оставлять пустой `listing_price`

## Что важно на защите

- Это operational dataset для MVP, а не учебная выборка модели.
- Он нужен, чтобы вся система вообще могла оценивать объекты по аналогам локально.
- Backend использует его как локальную рыночную базу.

## Что читать дальше

- как этот CSV импортируется: `backend/README.md`
- как из аналогов строится цена: `ml-service/README.md`
