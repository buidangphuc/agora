FROM golang:1.26 AS build
WORKDIR /src
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/migrate ./packages/go/cmd/migrate
ARG UNIT
RUN cp -R "./${UNIT:?}" /out/migrations && find /out -exec touch -t 197001010000 {} +

FROM gcr.io/distroless/static:nonroot
COPY --from=build /out/ /
WORKDIR /migrations
USER nonroot:nonroot
ENTRYPOINT ["/migrate"]
