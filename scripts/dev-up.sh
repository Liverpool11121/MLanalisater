#!/usr/bin/env bash

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"
RUN_DIR="${REPO_ROOT}/.run"
LOG_DIR="${RUN_DIR}/logs"

mkdir -p "${LOG_DIR}"

for env_file in "${REPO_ROOT}/.env" "${REPO_ROOT}/.env.local"; do
  if [[ -f "${env_file}" ]]; then
    set -a
    # shellcheck disable=SC1090
    source "${env_file}"
    set +a
    echo "[info] loaded env file: ${env_file}"
  fi
done

if [[ -z "${GO_BIN:-}" ]]; then
  if command -v go >/dev/null 2>&1; then
    GO_BIN="go"
  else
    GO_BIN="/c/Program Files/Go/bin/go.exe"
  fi
fi

if [[ -z "${PYTHON_BIN:-}" ]]; then
  if command -v python >/dev/null 2>&1; then
    PYTHON_BIN="python"
  elif command -v python3 >/dev/null 2>&1; then
    PYTHON_BIN="python3"
  else
    PYTHON_BIN="/c/msys64/ucrt64/bin/python.exe"
  fi
fi

NPM_BIN="${NPM_BIN:-npm}"
DOCKER_BIN="${DOCKER_BIN:-docker}"

BACKEND_HOST="${BACKEND_HOST:-127.0.0.1}"
BACKEND_PORT="${BACKEND_PORT:-8080}"
ML_HOST="${ML_HOST:-127.0.0.1}"
ML_PORT="${ML_PORT:-8090}"
FRONTEND_HOST="${FRONTEND_HOST:-127.0.0.1}"
FRONTEND_PORT="${FRONTEND_PORT:-3000}"
POSTGRES_HOST="${POSTGRES_HOST:-127.0.0.1}"
POSTGRES_PORT="${POSTGRES_PORT:-5432}"
POSTGRES_DB="${POSTGRES_DB:-mlanalisator}"
POSTGRES_USER="${POSTGRES_USER:-mlanalisator}"
POSTGRES_PASSWORD="${POSTGRES_PASSWORD:-mlanalisator}"

API_KEY="${API_KEY:-dev-api-key}"
ML_INTERNAL_API_KEY="${ML_INTERNAL_API_KEY:-ml-internal-dev-key}"
ML_SERVICE_API_KEY="${ML_SERVICE_API_KEY:-${ML_INTERNAL_API_KEY}}"
PUBLIC_AUTH_ENABLED="${PUBLIC_AUTH_ENABLED:-false}"
POSTGRES_DSN="${POSTGRES_DSN:-postgres://${POSTGRES_USER}:${POSTGRES_PASSWORD}@${POSTGRES_HOST}:${POSTGRES_PORT}/${POSTGRES_DB}?sslmode=disable}"
AUTO_START_POSTGRES="${AUTO_START_POSTGRES:-true}"
COMPOSE_FILE="${COMPOSE_FILE:-${REPO_ROOT}/infra/compose/docker-compose.yml}"
SEED_DATASET_PATH="${SEED_DATASET_PATH:-${REPO_ROOT}/seed/market_listings.csv}"
WORKER_POLL_INTERVAL="${WORKER_POLL_INTERVAL:-500ms}"
LISTING_HTML_FETCH_MODE="${LISTING_HTML_FETCH_MODE:-auto}"
LISTING_HTML_BROWSER_PATH="${LISTING_HTML_BROWSER_PATH:-}"
LISTING_HTML_BROWSER_BUDGET_MS="${LISTING_HTML_BROWSER_BUDGET_MS:-2000}"

BACKEND_LOG="${LOG_DIR}/backend.log"
ML_LOG="${LOG_DIR}/ml-service.log"
WORKER_LOG="${LOG_DIR}/worker.log"
FRONTEND_LOG="${LOG_DIR}/frontend.log"
PIDS_FILE="${RUN_DIR}/dev-up.pids"

BACKEND_PID=""
ML_PID=""
WORKER_PID=""
FRONTEND_PID=""
POSTGRES_STARTED_BY_SCRIPT="false"

require_cmd() {
  local label="$1"
  local target="$2"
  if [[ "$target" == */* || "$target" == *\\* ]]; then
    if [[ ! -x "$target" && ! -f "$target" ]]; then
      echo "[error] ${label} not found: ${target}" >&2
      exit 1
    fi
    return
  fi

  if ! command -v "$target" >/dev/null 2>&1; then
    echo "[error] ${label} not found in PATH: ${target}" >&2
    exit 1
  fi
}

cleanup_stale_pids() {
  if [[ ! -f "${PIDS_FILE}" ]]; then
    return
  fi

  while IFS='=' read -r key value; do
    case "$key" in
      ML_PID|BACKEND_PID|WORKER_PID|FRONTEND_PID)
        if [[ -n "${value}" ]] && kill -0 "${value}" >/dev/null 2>&1; then
          kill "${value}" >/dev/null 2>&1 || true
        fi
        ;;
    esac
  done < "${PIDS_FILE}"

  rm -f "${PIDS_FILE}"
}

ensure_port_free() {
  local name="$1"
  local host="$2"
  local port="$3"

  if "${PYTHON_BIN}" -c "import socket; s=socket.socket(); s.settimeout(0.5); code=s.connect_ex(('${host}', ${port})); s.close(); raise SystemExit(0 if code==0 else 1)" >/dev/null 2>&1; then
    echo "[error] ${name} port is already in use: ${host}:${port}" >&2
    echo "[error] stop the old process on this port and run the script again." >&2
    exit 1
  fi
}

wait_http() {
  local name="$1"
  local url="$2"
  local attempts="${3:-60}"

  for ((i = 1; i <= attempts; i++)); do
    if curl --silent --show-error --fail "$url" >/dev/null 2>&1; then
      echo "[ok] ${name} is ready: ${url}"
      return 0
    fi
    sleep 1
  done

  echo "[error] ${name} did not become ready: ${url}" >&2
  return 1
}

wait_tcp() {
  local name="$1"
  local host="$2"
  local port="$3"
  local attempts="${4:-30}"

  for ((i = 1; i <= attempts; i++)); do
    if "${PYTHON_BIN}" -c "import socket; socket.create_connection(('${host}', ${port}), 1).close()" >/dev/null 2>&1; then
      echo "[ok] ${name} tcp endpoint is ready: ${host}:${port}"
      return 0
    fi
    sleep 1
  done

  echo "[error] ${name} tcp endpoint is not reachable: ${host}:${port}" >&2
  return 1
}

cleanup() {
  set +e
  echo
  echo "[info] stopping local services..."

  if [[ -n "${FRONTEND_PID}" ]] && kill -0 "${FRONTEND_PID}" >/dev/null 2>&1; then
    kill "${FRONTEND_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${BACKEND_PID}" ]] && kill -0 "${BACKEND_PID}" >/dev/null 2>&1; then
    kill "${BACKEND_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${WORKER_PID}" ]] && kill -0 "${WORKER_PID}" >/dev/null 2>&1; then
    kill "${WORKER_PID}" >/dev/null 2>&1 || true
  fi
  if [[ -n "${ML_PID}" ]] && kill -0 "${ML_PID}" >/dev/null 2>&1; then
    kill "${ML_PID}" >/dev/null 2>&1 || true
  fi

  if [[ "${POSTGRES_STARTED_BY_SCRIPT}" == "true" ]] && command -v "${DOCKER_BIN}" >/dev/null 2>&1; then
    "${DOCKER_BIN}" compose -f "${COMPOSE_FILE}" stop postgres >/dev/null 2>&1 || true
  fi

  rm -f "${PIDS_FILE}"
}

trap cleanup EXIT INT TERM

require_cmd "Go" "${GO_BIN}"
require_cmd "Python" "${PYTHON_BIN}"
require_cmd "npm" "${NPM_BIN}"
require_cmd "curl" "curl"

cleanup_stale_pids

if [[ ! -d "${REPO_ROOT}/frontend/node_modules" ]]; then
  echo "[error] frontend/node_modules is missing. Run 'cd frontend && npm install' first." >&2
  exit 1
fi

ensure_port_free "backend" "${BACKEND_HOST}" "${BACKEND_PORT}"
ensure_port_free "ml-service" "${ML_HOST}" "${ML_PORT}"
ensure_port_free "frontend" "${FRONTEND_HOST}" "${FRONTEND_PORT}"

: > "${BACKEND_LOG}"
: > "${ML_LOG}"
: > "${WORKER_LOG}"
: > "${FRONTEND_LOG}"

echo "[info] repo root: ${REPO_ROOT}"
echo "[info] logs:"
echo "  - ${ML_LOG}"
echo "  - ${BACKEND_LOG}"
echo "  - ${WORKER_LOG}"
echo "  - ${FRONTEND_LOG}"
echo "[info] postgres dsn: ${POSTGRES_DSN}"
echo "[info] seed dataset: ${SEED_DATASET_PATH}"
echo "[info] worker poll interval: ${WORKER_POLL_INTERVAL}"
echo "[info] listing html fetch mode: ${LISTING_HTML_FETCH_MODE}"
echo "[info] browser budget ms: ${LISTING_HTML_BROWSER_BUDGET_MS}"

if [[ "${AUTO_START_POSTGRES}" == "true" ]]; then
  if command -v "${DOCKER_BIN}" >/dev/null 2>&1; then
    if "${DOCKER_BIN}" compose -f "${COMPOSE_FILE}" up -d postgres >/dev/null 2>&1; then
      POSTGRES_STARTED_BY_SCRIPT="true"
      echo "[ok] postgres container started via docker compose"
    else
      echo "[warn] could not start postgres via docker compose, assuming local postgres is already running"
    fi
  else
    echo "[warn] docker is not available, assuming local postgres is already running"
  fi
fi

if ! wait_tcp "postgres" "${POSTGRES_HOST}" "${POSTGRES_PORT}" 25; then
  echo "[error] postgres is required for this startup mode." >&2
  echo "[error] start local postgres on ${POSTGRES_HOST}:${POSTGRES_PORT} or disable this mode explicitly." >&2
  exit 1
fi

(
  cd "${REPO_ROOT}/ml-service"
  export PYTHONPATH="${REPO_ROOT}/ml-service"
  export ML_INTERNAL_API_KEY
  export ML_HTTP_ADDR="${ML_HOST}:${ML_PORT}"
  "${PYTHON_BIN}" -m uvicorn app.main:app --host "${ML_HOST}" --port "${ML_PORT}"
) >"${ML_LOG}" 2>&1 &
ML_PID=$!

wait_http "ml-service" "http://${ML_HOST}:${ML_PORT}/healthz"

(
  cd "${REPO_ROOT}/backend"
  export HTTP_ADDR="${BACKEND_HOST}:${BACKEND_PORT}"
  export ML_SERVICE_BASE_URL="http://${ML_HOST}:${ML_PORT}"
  export ML_SERVICE_API_KEY
  export API_KEY
  export PUBLIC_AUTH_ENABLED
  export POSTGRES_DSN
  export SEED_DATASET_PATH
  export WORKER_POLL_INTERVAL
  export LISTING_HTML_FETCH_MODE
  export LISTING_HTML_BROWSER_PATH
  export LISTING_HTML_BROWSER_BUDGET_MS
  "${GO_BIN}" run ./cmd/api
) >"${BACKEND_LOG}" 2>&1 &
BACKEND_PID=$!

wait_http "backend" "http://${BACKEND_HOST}:${BACKEND_PORT}/healthz"

(
  cd "${REPO_ROOT}/backend"
  export ML_SERVICE_BASE_URL="http://${ML_HOST}:${ML_PORT}"
  export ML_SERVICE_API_KEY
  export API_KEY
  export PUBLIC_AUTH_ENABLED
  export POSTGRES_DSN
  export SEED_DATASET_PATH
  export WORKER_POLL_INTERVAL
  export LISTING_HTML_FETCH_MODE
  export LISTING_HTML_BROWSER_PATH
  export LISTING_HTML_BROWSER_BUDGET_MS
  "${GO_BIN}" run ./cmd/worker
) >"${WORKER_LOG}" 2>&1 &
WORKER_PID=$!

(
  cd "${REPO_ROOT}/frontend"
  rm -rf .next
  export NEXT_PUBLIC_API_BASE_URL="http://${BACKEND_HOST}:${BACKEND_PORT}"
  export NEXT_PUBLIC_API_KEY="${API_KEY}"
  "${NPM_BIN}" run dev -- --hostname "${FRONTEND_HOST}" --port "${FRONTEND_PORT}"
) >"${FRONTEND_LOG}" 2>&1 &
FRONTEND_PID=$!

wait_http "frontend" "http://${FRONTEND_HOST}:${FRONTEND_PORT}"

cat > "${PIDS_FILE}" <<EOF
ML_PID=${ML_PID}
BACKEND_PID=${BACKEND_PID}
WORKER_PID=${WORKER_PID}
FRONTEND_PID=${FRONTEND_PID}
EOF

echo
echo "[ready] local environment is up"
echo "  - frontend:  http://${FRONTEND_HOST}:${FRONTEND_PORT}"
echo "  - backend:   http://${BACKEND_HOST}:${BACKEND_PORT}"
echo "  - ml-service:http://${ML_HOST}:${ML_PORT}"
echo "  - worker log:${WORKER_LOG}"
echo
echo "[info] press Ctrl+C to stop all services"

wait "${ML_PID}" "${BACKEND_PID}" "${WORKER_PID}" "${FRONTEND_PID}"
