FROM golang:1.26@sha256:32e4116251cf38ec753a68834050bf4c973d3fd6678ffc02a0d932d1bcd4b0f3
RUN apt-get update \
    && apt-get install -y --no-install-recommends python3-yaml \
    && rm -rf /var/lib/apt/lists/*
COPY --from=ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f /usr/bin/gitleaks /usr/local/bin/gitleaks
RUN curl -fsSLo /usr/local/bin/buf https://github.com/bufbuild/buf/releases/download/v1.72.0/buf-Linux-aarch64 \
    && echo "bdbb275fb9624104ef4d8513d269cc410a153138646e67136cb3f8cc185be289  /usr/local/bin/buf" | sha256sum -c - \
    && chmod +x /usr/local/bin/buf
RUN export GOBIN=/usr/local/bin \
    && go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12 \
    && go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@v1.6.2 \
    && go install connectrpc.com/connect/cmd/protoc-gen-connect-go@v1.16.2 \
    && go clean -cache -modcache
ENV GOTOOLCHAIN=local GOCACHE=/cache/go-build GOMODCACHE=/cache/go-mod
