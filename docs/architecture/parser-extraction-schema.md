# Parser Extraction Schema v1

Parsers normalize Avito and Cian listing pages into one internal property shape.

## Common rules

- `required` means the field must exist for every successful extraction result.
- `optional` means the field may be absent without failing parsing.
- `derived` means the field can be computed from raw content or URL.
- Parsing must not fail when only optional fields are missing.
- Parsing must fail when required fields for the detected `valuation_type` are missing.

## Normalized fields

| Field | Status | Notes |
| --- | --- | --- |
| `source_name` | required | `avito` or `cian` |
| `source_url` | required | original listing URL |
| `valuation_type` | required | `residential` or `commercial` |
| `property_type` | required | normalized property type |
| `commercial_subtype` | optional | required for successful commercial valuation |
| `address` | optional | raw address text |
| `district` | required if coordinates missing | location proxy |
| `latitude` | required if district missing | location proxy |
| `longitude` | required if district missing | location proxy |
| `area_total` | required | positive number |
| `area_living` | optional | residential only |
| `area_kitchen` | optional | residential only |
| `rooms` | optional | residential strongly preferred |
| `floor` | optional | used in both types |
| `floors_total` | optional | used in both types |
| `year_built` | optional | used mostly for residential |
| `condition` | optional | normalized quality/state |
| `has_balcony` | optional | residential |
| `has_elevator` | optional | residential |
| `has_parking` | optional | both |
| `has_separate_entrance` | optional | commercial |
| `line_type` | optional | commercial |
| `usage_type` | optional | commercial |
| `listing_price` | optional | used only for market comparison |
| `title` | optional | cached listing metadata |
| `description_text` | optional | cached listing metadata |

## Minimum successful extraction rules

### Residential

Required for downstream valuation:

- `valuation_type=residential`
- `property_type`
- `area_total`
- at least one location mode:
  - `district`
  - or `latitude` + `longitude`

### Commercial

Required for downstream valuation:

- `valuation_type=commercial`
- `property_type` or `commercial_subtype`
- `area_total`
- at least one location mode:
  - `district`
  - or `latitude` + `longitude`

## Partial parsing behavior

- If only optional fields are missing, parser returns a successful normalized payload.
- If required downstream valuation fields are missing, parser returns a failed result with explicit missing-field details.
- Cached raw metadata may still be stored even for failed parsing attempts.

