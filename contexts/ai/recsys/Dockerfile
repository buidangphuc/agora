# Python + JRE image running the offline ALS batch job. PySpark (pinned in
# uv.lock) bundles Spark itself, so `python -m recsys` runs in local[*]
# with no cluster; it only needs a Java runtime on PATH. (The former bitnami/spark
# base is no longer published on Docker Hub.) Spark 3.5 supports Java 17.
# The container's entrypoint IS the job (a CronJob invokes it); there is no server.
FROM python:3.11-slim-bookworm@sha256:239247b4474bd06f64928957080b8b3f0e6b889288c1d1c9cbe77ad489628254

RUN apt-get update \
    && apt-get install -y --no-install-recommends openjdk-17-jre-headless procps \
    && rm -rf /var/lib/apt/lists/*
ENV PYTHONUNBUFFERED=1 \
    UV_PROJECT_ENVIRONMENT=/opt/venv \
    UV_PYTHON_DOWNLOADS=never \
    UV_NO_CACHE=1 \
    UV_LINK_MODE=copy \
    UV_COMPILE_BYTECODE=1 \
    PATH="/opt/venv/bin:${PATH}"

WORKDIR /repo/contexts/ai/recsys

# Build context is the monorepo root (docker build -f contexts/ai/recsys/Dockerfile .): uv.lock
# installs modelregistry from ../../../packages/python/modelregistry, so
# the image keeps the layout of the monorepo under /repo.
COPY packages/python/modelregistry/ /repo/packages/python/modelregistry/
COPY contexts/ai/recsys/pyproject.toml contexts/ai/recsys/uv.lock ./
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4@sha256:5436c72d52c9c0d011010ce68f4c399702b3b0764adcf282fe0e546f20ebaef6,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --no-install-project

COPY contexts/ai/recsys/recsys/ ./recsys/
COPY contexts/ai/recsys/sample_data/ ./sample_data/

# Non-root for runtime; Spark needs a writable HOME for its scratch/ivy dirs.
RUN useradd --uid 1001 --create-home recsys
USER 1001

# Batch entrypoint. Config is entirely env-driven (see .env.example); the
# gitops CronJob supplies DATASET_DIR, QDRANT_URL, REDIS_*, ALS knobs.
ENTRYPOINT ["python", "-m", "recsys"]
