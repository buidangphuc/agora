FROM golang:1.26 AS build
WORKDIR /src
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./packages/go/cmd/migrate

FROM gcr.io/distroless/static:nonroot
ARG UNIT
WORKDIR /migrations
COPY --from=build /out/migrate /migrate
COPY ${UNIT:?} /migrations
USER nonroot:nonroot
ENTRYPOINT ["/migrate"]
