FROM mcr.microsoft.com/playwright/python:v1.48.0-noble

ENV UV_PROJECT_ENVIRONMENT=/opt/venv \
    UV_PYTHON_DOWNLOADS=never \
    UV_NO_CACHE=1 \
    UV_LINK_MODE=copy \
    UV_COMPILE_BYTECODE=1 \
    PATH="/opt/venv/bin:${PATH}"

WORKDIR /workspace

# Install dependencies first for layer caching
COPY pyproject.toml uv.lock ./
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --all-extras

# Install Chromium browser binary and system dependencies
RUN playwright install chromium --with-deps

# Copy platform-e2e source
COPY --chown=pwuser:pwuser . .
RUN chown pwuser:pwuser /workspace
USER pwuser

ENV BASE_URL=http://host.docker.internal:3000
ENV GATEWAY_URL=http://team-gateway-svc:8080
ENV HEADLESS=true
ENV PYTHONUNBUFFERED=1

CMD ["pytest", "-q", "--tb=short"]
