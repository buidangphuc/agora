# syntax=docker/dockerfile:1.7@sha256:a57df69d0ea827fb7266491f2813635de6f17269be881f696fbfdf2d83dda33e
# The DuckDB adapter uses CGO, so this image is glibc-based and not built by infra/docker/go.Dockerfile.
FROM golang:1.26-bookworm@sha256:d82c8c8dab5c865232fec0667bc1d1e7796800739ec1cac0c9ba88dd744adeb0 AS build
WORKDIR /src
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out/bin /out/data && CGO_ENABLED=1 go build -trimpath -o /out/bin/ ./contexts/analytics/analytics/cmd/... && touch -t 197001010000 /out/bin/* /out/data

FROM gcr.io/distroless/cc-debian12:nonroot@sha256:9dac0a79194e45a7da0158a9c6da57b217585af0786db3845d1f0ec1a0dd182f
WORKDIR /
COPY --from=build /out/bin/ /
# A fresh named volume mounted at /data inherits this ownership, so DuckDB and the Parquet export can write to it.
COPY --from=build --chown=nonroot:nonroot /out/data /data
ENV GRPC_PORT=50059
EXPOSE 50059
USER nonroot:nonroot
ENTRYPOINT ["/consumer"]
