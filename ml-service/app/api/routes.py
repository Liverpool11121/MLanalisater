import os
import threading
import time

from fastapi import APIRouter, HTTPException, Request
from fastapi.responses import PlainTextResponse

from app.schemas.predict import PredictRequest, PredictResponse
from app.services.predictor import PredictorService

router = APIRouter()
predictor = PredictorService()
_metrics_lock = threading.Lock()
_request_count = 0
_duration_ms_sum = 0.0


@router.get("/healthz")
def healthz() -> dict[str, str]:
    return {"status": "ok"}


@router.get("/metrics", response_class=PlainTextResponse)
def metrics() -> str:
    with _metrics_lock:
        return (
            "# HELP ml_requests_total Total ML requests.\n"
            "# TYPE ml_requests_total counter\n"
            f"ml_requests_total {_request_count}\n"
            "# HELP ml_request_duration_milliseconds_sum Sum of ML request durations.\n"
            "# TYPE ml_request_duration_milliseconds_sum counter\n"
            f"ml_request_duration_milliseconds_sum {_duration_ms_sum:.0f}\n"
        )


@router.post("/internal/v1/predict", response_model=PredictResponse)
def predict(payload: PredictRequest, request: Request) -> PredictResponse:
    required_api_key = os.getenv("ML_INTERNAL_API_KEY", "")
    if required_api_key and request.headers.get("x-internal-api-key") != required_api_key:
        raise HTTPException(status_code=401, detail="missing or invalid internal api key")

    started_at = time.perf_counter()
    try:
        response = predictor.predict(payload, request_id=request.headers.get("x-request-id"))
        return response
    except ValueError as error:
        raise HTTPException(status_code=400, detail=str(error)) from error
    finally:
        elapsed_ms = (time.perf_counter() - started_at) * 1000.0
        with _metrics_lock:
            global _request_count, _duration_ms_sum
            _request_count += 1
            _duration_ms_sum += elapsed_ms
