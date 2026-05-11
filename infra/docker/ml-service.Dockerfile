FROM python:3.13-slim
WORKDIR /app

COPY pyproject.toml README.md ./
COPY app ./app
COPY artifacts ./artifacts

RUN pip install --no-cache-dir .

EXPOSE 8090
CMD ["python", "-m", "app.main"]
