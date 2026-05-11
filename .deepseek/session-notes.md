# Сессия 2026-05-09: исправление ML-моделей и Docker-сборки

## Что сделано

### Баг 1: ML-модели не работали в Docker (500 Internal Server Error)
- **Причина**: `backend.Dockerfile` не копировал `migrations/` в финальный образ. Миграция `000004` (колонка `model_id`) никогда не применялась.
- **Исправление**: Добавлен `COPY --from=build /src/migrations /app/migrations` в `infra/docker/backend.Dockerfile`.
- **Проверка**: После пересборки и `docker compose down -v` (сброс volume) — predict работает, p50=8.6M, 5 comparables.

### Баг 2: `dev-up.sh` — ML_SERVICE_API_KEY экспортировался пустым
- **Причина**: `export ML_SERVICE_API_KEY` без присвоения значения.
- **Исправление**: Строка `ML_SERVICE_API_KEY="${ML_SERVICE_API_KEY:-${ML_INTERNAL_API_KEY}}"` в `scripts/dev-up.sh`.

### Баг 3: Cian URL → 403 / WAF-блок
- **Причина**: Cian блокирует IP дата-центров (94.241.x.x). Даже headless Chromium детектится.
- **Исправления**:
  - `infra/docker/backend.Dockerfile`: `apk add chromium` + зависимости (~632 MB образ)
  - `listinghtml.go`: `--no-sandbox`, `--headless=new`, `--disable-dev-shm-usage`, anti-detection флаги
  - `listinghtml.go`: `chromium-browser` в `detectBrowserBinary()`
  - `listinghtml.go`: `isWAFBlock()` + `isWAFError()` — ошибка WAF не теряется при fallback
  - `listinghtml.go`: HTTP-фетчер — `Sec-Fetch-*` заголовки
  - `docker-compose.yml`: `LISTING_HTML_FETCH_MODE=auto`, `LISTING_HTML_BROWSER_BUDGET_MS=5000` для backend и worker
- **Результат**: Понятная ошибка «source blocked the request (WAF/CAPTCHA); the remote IP may be flagged as non-residential». Для обхода нужен residential IP (хост) или прокси.

## Тестирование (все эндпоинты зелёные)
- `GET /healthz` (8080/8090/3000) ✅
- `POST /api/v1/valuation/by-payload` residential ✅ p50=8,605,538
- `POST /api/v1/valuation/by-payload` commercial ✅ p50=12,900,000
- `POST /api/v1/valuation/by-payload` sklearn (tx_gradient_boosting_v1) ✅ p50=7,942,650
- `GET /api/v1/models` ✅ 4 модели
- Frontend `http://localhost:3000` ✅ CORS OK, API URL `http://localhost:8080` запечён в JS
