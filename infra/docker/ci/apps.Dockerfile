FROM node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates git make libgomp1 openjdk-17-jre-headless procps python3-jsonschema python3-pytest python3-yaml \
    && rm -rf /var/lib/apt/lists/*
COPY --from=ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f /usr/bin/gitleaks /usr/local/bin/gitleaks
COPY --from=ghcr.io/astral-sh/uv:0.5.4@sha256:5436c72d52c9c0d011010ce68f4c399702b3b0764adcf282fe0e546f20ebaef6 /uv /usr/local/bin/uv
RUN UV_PYTHON_INSTALL_DIR=/opt/python uv python install 3.10 3.11 3.12
RUN npm install -g @fission-ai/openspec@1.12.0 && npm cache clean --force
ENV UV_PYTHON_INSTALL_DIR=/opt/python UV_PYTHON_PREFERENCE=only-managed UV_PYTHON_DOWNLOADS=never \
    UV_CACHE_DIR=/cache/uv UV_LINK_MODE=copy npm_config_cache=/cache/npm
