# syntax=docker/dockerfile:1
# The DuckDB adapter uses CGO, so this image is glibc-based and not built by infra/docker/go.Dockerfile.
FROM golang:1.26-bookworm AS build
WORKDIR /src
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out/bin /out/data && CGO_ENABLED=1 go build -trimpath -o /out/bin/ ./contexts/analytics/analytics/cmd/... && touch -t 197001010000 /out/bin/* /out/data

FROM gcr.io/distroless/cc-debian12:nonroot
WORKDIR /
COPY --from=build /out/bin/ /
# A fresh named volume mounted at /data inherits this ownership, so DuckDB and the Parquet export can write to it.
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV GRPC_PORT=50059
EXPOSE 50059
USER nonroot:nonroot
ENTRYPOINT ["/consumer"]
