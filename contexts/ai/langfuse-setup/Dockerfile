FROM python:3.12-alpine AS base
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    UV_PROJECT_ENVIRONMENT=/opt/venv \
    UV_PYTHON_DOWNLOADS=never \
    UV_NO_CACHE=1 \
    UV_LINK_MODE=copy \
    UV_COMPILE_BYTECODE=1 \
    PATH="/opt/venv/bin:${PATH}"
WORKDIR /app
COPY pyproject.toml uv.lock ./
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --no-install-project
COPY langfuse_setup ./langfuse_setup
COPY evaluators ./evaluators
COPY datasets ./datasets
COPY prompts ./prompts
RUN adduser -S -D -H -u 1001 app
USER 1001

FROM base AS job
ENTRYPOINT ["python", "-m", "langfuse_setup"]
CMD ["bootstrap"]
