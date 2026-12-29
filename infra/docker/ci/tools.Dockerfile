FROM golang:1.26@sha256:32e4116251cf38ec753a68834050bf4c973d3fd6678ffc02a0d932d1bcd4b0f3
RUN apt-get update \
    && apt-get install -y --no-install-recommends jq python3-yaml xxd \
    && rm -rf /var/lib/apt/lists/*
COPY --from=node:22-slim@sha256:c88745c2d38bc82ba20d2bdfdb18423b1d2b8968dbcfc6dbae140044ed14b31e /usr/local/bin/node /usr/local/bin/node
COPY --from=ghcr.io/astral-sh/uv:0.5.4@sha256:5436c72d52c9c0d011010ce68f4c399702b3b0764adcf282fe0e546f20ebaef6 /uv /usr/local/bin/uv
COPY --from=alpine/helm:4.2.4@sha256:76c375eed56144c68d6197c55bc5a4552fb42002190b796729901cbab3ae6e51 /usr/bin/helm /usr/local/bin/helm
COPY --from=registry.k8s.io/kubectl:v1.33.9@sha256:ca9eb7966d4cae76fe34deca5c3096970e1494decac445a1e04df9e05af70790 /bin/kubectl /usr/local/bin/kubectl
COPY --from=mikefarah/yq:4.54.3@sha256:7834187596ad56fd5a81436114e0b0b9dd54c91bb43946d1f7145b2be5f9c3d2 /usr/bin/yq /usr/local/bin/yq
COPY --from=prom/prometheus:v2.55.1@sha256:2659f4c2ebb718e7695cb9b25ffa7d6be64db013daba13e05c875451cf51b0d3 /bin/promtool /usr/local/bin/promtool
COPY --from=docker:29-cli@sha256:cc8dfc3346c62e18fef4a763004e6a4a09edbe23c2796b5a531bc416fea27439 /usr/local/bin/docker /usr/local/bin/docker
COPY --from=docker:29-cli@sha256:cc8dfc3346c62e18fef4a763004e6a4a09edbe23c2796b5a531bc416fea27439 /usr/local/libexec/docker/cli-plugins/docker-compose /usr/local/libexec/docker/cli-plugins/docker-compose
COPY --from=aquasec/trivy:latest@sha256:8f6bb947dbc528902e11f2f5be52f7b519f6a39d5d148f41166f2040499768fb /usr/local/bin/trivy /usr/local/bin/trivy
RUN UV_PYTHON_INSTALL_DIR=/opt/python uv python install 3.12
ENV GOTOOLCHAIN=local GOCACHE=/cache/go-build GOMODCACHE=/cache/go-mod \
    UV_PYTHON_INSTALL_DIR=/opt/python UV_PYTHON_PREFERENCE=only-managed UV_PYTHON_DOWNLOADS=never UV_CACHE_DIR=/cache/uv UV_LINK_MODE=copy
