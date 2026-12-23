FROM python:3.12-alpine

WORKDIR /app

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    UV_PROJECT_ENVIRONMENT=/opt/venv \
    UV_PYTHON_DOWNLOADS=never \
    UV_NO_CACHE=1 \
    UV_LINK_MODE=copy \
    UV_COMPILE_BYTECODE=1 \
    PATH="/opt/venv/bin:${PATH}"

COPY pyproject.toml uv.lock ./
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --no-install-project

COPY modelserve/ modelserve/

RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen

RUN adduser -D -H -u 1001 app
USER 1001

EXPOSE 8100

HEALTHCHECK --interval=10s --timeout=3s --retries=3 \
    CMD python -c "import urllib.request as u; u.urlopen('http://127.0.0.1:8100/healthz', timeout=2)"

CMD ["python", "-m", "modelserve"]
