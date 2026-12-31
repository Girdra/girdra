# syntax=docker/dockerfile:1.7
# Go compiles for the target platform from the one of the builder: no emulation.
FROM --platform=$BUILDPLATFORM golang:1.27-alpine AS build
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY internal ./internal
COPY cmd/api ./cmd/api
COPY cmd/healthcheck ./cmd/healthcheck
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    export CGO_ENABLED=0 GOOS=linux GOARCH=$TARGETARCH && \
    go build -trimpath -ldflags="-s -w" -o /out/girdra-api ./cmd/api && \
    go build -trimpath -ldflags="-s -w" -o /out/girdra-healthcheck ./cmd/healthcheck && \
    mkdir /out/files /out/keys

FROM gcr.io/distroless/static-debian13:nonroot
LABEL org.opencontainers.image.title="Girdra API" \
      org.opencontainers.image.licenses="AGPL-3.0" \
      org.opencontainers.image.source="https://github.com/NyeKo-ItL/girdra"
# Version and commit, such as 1.2.3+1a2b3c4d5e6f: exposed by /health and shown in the interface.
ARG APP_VERSION=dev
ENV APP_VERSION=${APP_VERSION}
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
