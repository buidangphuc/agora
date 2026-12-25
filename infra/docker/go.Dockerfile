FROM golang:1.26 AS build
WORKDIR /src
COPY . .
ARG UNIT
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    mkdir -p /out && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ "./${UNIT:?}/cmd/..." && touch -t 197001010000 /out/*

FROM gcr.io/distroless/static:nonroot
WORKDIR /
COPY --from=build /out/ /
USER nonroot:nonroot
ENTRYPOINT ["/server"]
