# syntax=docker/dockerfile:1.7@sha256:a57df69d0ea827fb7266491f2813635de6f17269be881f696fbfdf2d83dda33e

# Build stage: resolve deps into an isolated virtualenv
FROM python:3.12-alpine@sha256:3ed2b2d6f92e4b4fce1ae0ea0e6759f05799626387ec288962e947565ab7d3dc AS builder

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    UV_CACHE_DIR=/tmp/uv-cache \
    UV_LINK_MODE=copy \
    UV_PROJECT_ENVIRONMENT=/app/.venv

WORKDIR /app

RUN apk add --no-cache build-base zlib-dev

COPY --from=ghcr.io/astral-sh/uv:0.5.4@sha256:5436c72d52c9c0d011010ce68f4c399702b3b0764adcf282fe0e546f20ebaef6 /uv /usr/local/bin/uv
COPY pyproject.toml uv.lock ./
# Opt-in optional extras (e.g. --build-arg UV_EXTRAS="ai kafka").
# Defaults to empty so the minimal-core image stays small.
ARG UV_EXTRAS=""
RUN --mount=type=cache,target=/tmp/uv-cache \
    uv sync --frozen --no-dev --no-install-project \
    $(for e in $UV_EXTRAS; do printf -- '--extra %s ' "$e"; done)

FROM scratch AS contract

# Proto stage: the gRPC stubs under app/transport/grpc/_pb are generated and not
# committed, so a clean checkout has none. Generate them with the grpcio-tools version
# pinned in uv.lock; kept out of the app venv. The contract lives outside this build
# context, in contracts (ADR-0021): compose and `make docker-build`
# pass it as the named build context `contract`. A build without it fails here.
FROM python:3.12-alpine@sha256:3ed2b2d6f92e4b4fce1ae0ea0e6759f05799626387ec288962e947565ab7d3dc AS protogen
ENV UV_CACHE_DIR=/tmp/uv-cache \
    UV_LINK_MODE=copy \
    UV_PROJECT_ENVIRONMENT=/opt/venv \
    PATH="/opt/venv/bin:${PATH}"
WORKDIR /repo/contexts/ai/ai
COPY --from=ghcr.io/astral-sh/uv:0.5.4@sha256:5436c72d52c9c0d011010ce68f4c399702b3b0764adcf282fe0e546f20ebaef6 /uv /usr/local/bin/uv
COPY pyproject.toml uv.lock ./
RUN --mount=type=cache,target=/tmp/uv-cache \
    uv sync --frozen --only-group proto
COPY --from=contract platform /repo/contracts/platform
COPY scripts/gen_proto.py ./scripts/gen_proto.py
RUN python -m scripts.gen_proto

# Runtime stage: minimal image, non-root, healthcheck
FROM python:3.12-alpine@sha256:3ed2b2d6f92e4b4fce1ae0ea0e6759f05799626387ec288962e947565ab7d3dc AS runtime

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PATH="/app/.venv/bin:${PATH}"

RUN addgroup -S -g 1001 app \
    && adduser -S -u 1001 -G app -h /app -s /sbin/nologin app

WORKDIR /app

COPY --from=builder --chown=app:app /app/.venv /app/.venv
COPY --chown=app:app app ./app
COPY --from=protogen --chown=app:app /repo/contexts/ai/ai/app/transport/grpc/_pb ./app/transport/grpc/_pb
COPY --chown=app:app scripts ./scripts
COPY --chown=app:app main.py ./

USER app

EXPOSE 8000 50060

HEALTHCHECK --interval=30s --timeout=5s --start-period=15s --retries=3 \
    CMD python -c "import os, urllib.request, sys; port = os.environ.get('SERVER_PORT', '8000'); sys.exit(0 if urllib.request.urlopen(f'http://localhost:{port}/healthz', timeout=3).status == 200 else 1)"

# Exec form: python is PID 1 and receives SIGTERM. app.serve marks /readyz 503 on
# SIGTERM, keeps the listener open SHUTDOWN_READINESS_DELAY_SECONDS, then runs
# uvicorn's graceful shutdown (GRACEFUL_SHUTDOWN_TIMEOUT_SECONDS). Host/port come
# from SERVER_HOST / SERVER_PORT (default 0.0.0.0:8000).
CMD ["python", "-m", "app.serve"]
