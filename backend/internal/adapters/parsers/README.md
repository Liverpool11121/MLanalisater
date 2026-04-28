# Parsers

## Зачем нужен этот блок

Этот блок отвечает за сценарий "оценить объект по ссылке на объявление".

Если backend — дирижёр, то парсеры — это модуль, который умеет взять страницу Avito или Cian и превратить её в нормализованный `Property`.

`Нормализованный` означает "приведённый к общей схеме". То есть независимо от того, как сайт называет поля, внутри проекта мы хотим получить единый набор:

- `valuation_type`
- `property_type`
- `commercial_subtype`
- `district`
- `area_total`
- `rooms`
- `floor`
- `condition`
- `listing_price`

## Из чего состоит подсистема

- `avito/parser.go` — парсер Avito
- `cian/parser.go` — парсер Cian
- `listinghtml/listinghtml.go` — общий механизм загрузки HTML и извлечения полей

## Как это работает

Сценарий выглядит так:

1. backend получает URL
2. выбирает подходящий парсер через `Supports()`
3. парсер скачивает HTML
4. из HTML или URL определяет тип объекта
5. вытаскивает нужные поля
6. собирает `domain.Property`
7. дальше этот объект идёт в обычный pipeline оценки

## Как определяется источник

Очень простое правило:

```go
func (p *Parser) Supports(rawURL string) bool {
    return strings.Contains(strings.ToLower(rawURL), "avito.ru")
}
```

То же самое сделано для `cian.ru`.

Это MVP-подход: дешёвый, понятный и достаточный для двух источников.

## Как загружается HTML

Самая важная часть находится в `listinghtml.HTTPFetcher`.

```go
func (f *HTTPFetcher) Fetch(ctx context.Context, rawURL string) (string, error) {
    switch f.mode {
    case "browser":
        return f.fetchViaBrowser(ctx, rawURL)
    case "http":
        return f.fetchViaHTTP(ctx, rawURL)
    default:
        if shouldPreferHTTP(rawURL) {
            return f.fetchViaHTTP(ctx, rawURL)
        }
        if markup, err := f.fetchViaHTTP(ctx, rawURL); err == nil {
            return markup, nil
        } else if !shouldFallbackToBrowser(err) {
            return "", err
        }
        if markup, err := f.fetchViaBrowser(ctx, rawURL); err == nil {
            return markup, nil
        }
        return f.fetchViaHTTP(ctx, rawURL)
    }
}
```

### Что это означает по-человечески

Есть три режима:

- `http` — просто скачать страницу обычным HTTP-запросом
- `browser` — открыть страницу headless-браузером
- `auto` — сначала попробовать HTTP, а если сайт защищается, попробовать браузер

`headless browser` — это Chrome/Edge без видимого окна. Он нужен, потому что некоторые сайты плохо отдают контент обычным ботам.

## Почему нужен browser fallback

Сайты объявлений часто:

- режут автоматические запросы
- требуют JavaScript
- возвращают 429 или неполный HTML

Поэтому в проекте есть запасной путь:

```go
args := []string{
    "--headless",
    "--disable-gpu",
    "--dump-dom",
    rawURL,
}
```

Это не идеальный продовый веб-скрейпинг, но для MVP очень практичное решение.

## Как определяется тип объекта

Сначала код ищет явный `data-type` в HTML:

```go
if value, ok := ExtractArticleDataType(markup); ok {
    return value, true
}
```

Если этого не получилось, используются эвристики:

- по URL
- по заголовку
- по ключевым словам в тексте

`эвристика` — это простое практическое правило, а не стопроцентно формальный алгоритм.

## Как вытаскиваются поля

Сначала система пытается найти разметку вида `data-field="..."`.

```go
pattern := fmt.Sprintf(`(?is)<[^>]*\\sdata-field=["']%s["'][^>]*>(.*?)</[^>]+>`, regexp.QuoteMeta(field))
```

Если такого поля нет, включаются запасные функции:

- `extractAddress`
- `extractDistrict`
- `extractAreaTotal`
- `extractRooms`
- `extractFloorPair`
- `extractListingPrice`

То есть логика построена по принципу:

- сначала ищем "чистый" источник
- если его нет, пытаемся догадаться по тексту страницы

## Особенности Avito и Cian

### Avito

В `avito/parser.go` есть дополнительный fallback в сторону URL.

Если из HTML не удалось достать часть полей, парсер пытается восстановить их из ссылки:

```go
urlArea, urlRooms, urlFloor, urlFloorsTotal := inferResidentialFieldsFromURL(rawURL)
if areaTotal == nil {
    areaTotal = urlArea
}
```

Это важно, потому что Avito иногда отдаёт HTML не полностью.

### Cian

У Cian путь чуть строже: если обязательные поля не извлеклись, парсер скорее вернёт ошибку.

То есть Cian-парсер меньше "достраивает" данные из URL, а больше опирается на HTML.

## Что считается обязательным

Критичное поле — `area_total`.

Если площадь не извлечена, оценка дальше почти не имеет смысла, и парсер возвращает ошибку.

## Что происходит после парсинга

На выходе парсер создаёт `domain.Property`, например:

```go
return domain.Property{
    SourceURL:     &rawURL,
    ValuationType: domain.ValuationTypeResidential,
    PropertyType:  stringPtr(propertyType),
    District:      district,
    AreaTotal:     areaTotal,
    Rooms:         rooms,
    Floor:         floor,
    ListingPrice:  listingPrice,
}, nil
```

Дальше этот объект уже ничем не отличается от ручного payload.

Это сильная сторона архитектуры: после этапа парсинга вся система работает по единому формату.

## Что важно на защите

- Парсеры не считают цену, а только нормализуют входной объект.
- Основной общий код парсинга лежит в `listinghtml`.
- Для нестабильных сайтов используется fallback на headless browser.
- Avito и Cian имеют разные особенности, но приводятся к одной доменной модели.

## Ограничения текущей реализации

- поддерживаются только `Avito` и `Cian`
- логика извлечения сильно зависит от HTML сайта
- эвристики по заголовкам и URL не гарантируют идеальную точность
- для боевого масштаба понадобились бы более надёжные антибот-стратегии и мониторинг качества парсинга

## Что читать дальше

- как парсинг встраивается в общий сценарий: `backend/README.md`
- как из `candidate_pool` строится цена: `ml-service/README.md`
