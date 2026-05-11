import os

from fastapi import FastAPI

from app.api.routes import router

app = FastAPI(title="MLanalisator ML Service", version="1.0.0")
app.include_router(router)


def _resolve_bind() -> tuple[str, int]:
    raw_addr = os.getenv("ML_HTTP_ADDR", "0.0.0.0:8090")
    if ":" in raw_addr:
        host, port = raw_addr.rsplit(":", 1)
        return host or "0.0.0.0", int(port)

    return "0.0.0.0", int(os.getenv("ML_HTTP_PORT", "8090"))


if __name__ == "__main__":
    import uvicorn

    host, port = _resolve_bind()
    uvicorn.run(
        "app.main:app",
        host=host,
        port=port,
        reload=False,
    )
