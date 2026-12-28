# Weekly fine-tuning job image (add-platform-finetune). The container's entrypoint IS the job
# (a CronJob / `docker compose --profile jobs run` invokes it); there is no server.
#
# CPU-buildable: nothing here needs a GPU at build time. PyPI's linux torch wheel bundles the CUDA
# runtime, so the same image trains on the nvidia.com/gpu node and builds on a plain CPU host.
#
# Build context is this directory (docker build contexts/ai/finetune). modelregistry lives in the
# monorepo (packages/python/modelregistry), outside that context, so infra/compose/services.yaml
# passes it as the named build context `modelregistry`. Without it (plain `docker build`) the image
# still builds but has no registry library, and `python main.py run` fails closed on import.
FROM scratch AS modelregistry

FROM python:3.11-slim-bookworm@sha256:239247b4474bd06f64928957080b8b3f0e6b889288c1d1c9cbe77ad489628254
ENV PYTHONUNBUFFERED=1 \
    MLFLOW_TRACKING_URI=http://mlflow:5050 \
    UV_PROJECT_ENVIRONMENT=/opt/venv \
    UV_PYTHON_DOWNLOADS=never \
    UV_NO_CACHE=1 \
    UV_LINK_MODE=copy \
    UV_COMPILE_BYTECODE=1 \
    PATH="/opt/venv/bin:${PATH}"
# MODELREGISTRY_POLICIES is deliberately unset: the policies.yaml packaged in modelregistry holds the
# finetune-classifier gate. Set it only to override with another file.

WORKDIR /repo/contexts/ai/finetune

# The `train` + `cpu` extras from uv.lock, which names modelregistry as
# ../../../packages/python/modelregistry, so the image keeps the layout of the monorepo.
COPY --from=modelregistry / /repo/packages/python/modelregistry/
COPY pyproject.toml uv.lock README.md main.py ./
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4@sha256:5436c72d52c9c0d011010ce68f4c399702b3b0764adcf282fe0e546f20ebaef6,source=/uv,target=/usr/local/bin/uv \
    uv sync --frozen --extra train --extra cpu --no-install-project --no-install-package modelregistry

COPY src/ ./src/
COPY config/ ./config/
# Editable: artifact paths resolve relative to the project directory.
RUN --mount=from=ghcr.io/astral-sh/uv:0.5.4@sha256:5436c72d52c9c0d011010ce68f4c399702b3b0764adcf282fe0e546f20ebaef6,source=/uv,target=/usr/local/bin/uv \
    skip="--no-install-package modelregistry"; \
    if [ -f /repo/packages/python/modelregistry/pyproject.toml ]; then skip=; fi; \
    uv sync --frozen --extra train --extra cpu $skip

RUN useradd --uid 1001 --create-home finetune && mkdir -p artifacts logs && chown -R 1001 artifacts logs
USER 1001

ENTRYPOINT ["python", "main.py", "run"]
