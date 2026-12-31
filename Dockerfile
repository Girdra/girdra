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
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/girdra-healthcheck ./cmd/healthcheck && \
    mkdir /out/files /out/keys

FROM gcr.io/distroless/static-debian13:nonroot
# Short commit SHA set at build time (--build-arg GIT_SHA), exposed by /health and shown in the interface.
ARG GIT_SHA=dev
ENV APP_VERSION=${GIT_SHA}
WORKDIR /app
COPY --from=build /out/girdra-api /app/girdra-api
COPY --from=build /out/girdra-healthcheck /app/girdra-healthcheck
# Attachments. A new named volume mounted here takes this owner and mode.
COPY --from=build --chown=nonroot:nonroot --chmod=0700 /out/files /data/files
# The key that encrypts the settings, created at the first start. Keep it apart from MongoDB.
COPY --from=build --chown=nonroot:nonroot --chmod=0700 /out/keys /data/keys
ENV GIRDRA_FILES_DIR=/data/files \
    GIRDRA_SETTINGS_KEY_FILE=/data/keys/settings.key
VOLUME ["/data/files", "/data/keys"]
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=5s --timeout=2s --start-period=120s --retries=3 CMD ["/app/girdra-healthcheck"]
ENTRYPOINT ["/app/girdra-api"]
