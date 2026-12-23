FROM python:3.12-slim AS base
ENV UV_PROJECT_ENVIRONMENT=/opt/venv \
    UV_PYTHON_DOWNLOADS=never \
    UV_NO_CACHE=1 \
    UV_LINK_MODE=copy \
    UV_COMPILE_BYTECODE=1 \
    PATH="/opt/venv/bin:${PATH}"
WORKDIR /app
RUN apt-get update \
    && apt-get install -y --no-install-recommends libgomp1 \
    && rm -rf /var/lib/apt/lists/*
COPY pyproject.toml uv.lock ./
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --no-install-project
COPY forecast ./forecast
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --no-editable
RUN useradd --system --uid 1001 --no-create-home app

FROM base AS test
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --no-editable --extra dev
COPY tests ./tests
USER 1001
CMD ["pytest", "-q", "tests/"]

FROM base AS job
USER 1001
ENV INPUT_DIR=/data
ENTRYPOINT ["python", "-m", "forecast"]
CMD ["run"]
