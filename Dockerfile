# syntax=docker/dockerfile:1.7
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY internal ./internal
COPY cmd/api ./cmd/api
COPY cmd/healthcheck ./cmd/healthcheck
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/girdra-api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/girdra-healthcheck ./cmd/healthcheck

FROM gcr.io/distroless/static-debian13:nonroot
# Short commit SHA set at build time (--build-arg GIT_SHA), exposed by /health and shown in the interface.
ARG GIT_SHA=dev
ENV APP_VERSION=${GIT_SHA}
WORKDIR /app
COPY --from=build /out/girdra-api /app/girdra-api
COPY --from=build /out/girdra-healthcheck /app/girdra-healthcheck
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=5s --timeout=2s --start-period=120s --retries=3 CMD ["/app/girdra-healthcheck"]
ENTRYPOINT ["/app/girdra-api"]
