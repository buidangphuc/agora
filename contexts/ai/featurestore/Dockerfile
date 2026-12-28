FROM python:3.12-slim@sha256:5b5fe805d367f8f5a359ded6ab2652b7f9a206453ee6ee789c0045ba6ec15016 AS base
ENV UV_PROJECT_ENVIRONMENT=/opt/venv \
    UV_PYTHON_DOWNLOADS=never \
    UV_NO_CACHE=1 \
    UV_LINK_MODE=copy \
    UV_COMPILE_BYTECODE=1 \
    PATH="/opt/venv/bin:${PATH}"
WORKDIR /app
COPY pyproject.toml uv.lock ./
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4@sha256:5436c72d52c9c0d011010ce68f4c399702b3b0764adcf282fe0e546f20ebaef6,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --no-install-project
COPY . .
RUN useradd --system --uid 1001 --no-create-home app \
    && mkdir -p /features && chown 1001:1001 /features

# docker build --target test .
FROM base AS test
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4@sha256:5436c72d52c9c0d011010ce68f4c399702b3b0764adcf282fe0e546f20ebaef6,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --all-extras --no-install-project
USER 1001
CMD ["pytest", "-v", "tests/"]

# default (last) stage: the batch job
FROM base AS job
USER 1001
ENV FEATURESTORE_INPUT_DIR=/data FEATURESTORE_OFFLINE_DIR=/features
ENTRYPOINT ["python", "-m", "featurestore"]
CMD ["materialize"]
