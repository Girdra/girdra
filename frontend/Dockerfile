# syntax=docker/dockerfile:1.7
# The built files are the same for every platform.
FROM --platform=$BUILDPLATFORM node:26-alpine AS build
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
# Node 26 no longer ships corepack: pnpm is installed with npm, at a fixed version.
RUN npm install --global pnpm@12.4.1
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY . .
# Version and commit, such as 1.2.3+1a2b3c4d5e6f, written in the bundle.
ARG APP_VERSION=dev
ARG VITE_SYNC_REPLICA_ENABLED=true
ENV VITE_APP_VERSION=${APP_VERSION} \
    VITE_SYNC_REPLICA_ENABLED=${VITE_SYNC_REPLICA_ENABLED}
RUN pnpm build

FROM nginx:1.31.0-alpine
LABEL org.opencontainers.image.title="Girdra web" \
      org.opencontainers.image.licenses="AGPL-3.0" \
      org.opencontainers.image.source="https://github.com/Girdra/girdra"
# Updates the packages of the distribution before privileges are reduced. The release workflow changes
# PACKAGES_REFRESH every week, so that the layer is rebuilt (and not taken from the build cache) at least then.
ARG PACKAGES_REFRESH=manual
RUN apk upgrade --no-cache \
    && mkdir -p /var/cache/nginx /etc/nginx/conf.d \
    && chown -R nginx:nginx /var/cache/nginx /etc/nginx/conf.d /usr/share/nginx/html
COPY nginx-main.conf /etc/nginx/nginx.conf
# The template is rendered at start-up by the entrypoint of the nginx image (envsubst).
# TRUSTED_PROXIES (optional) and ALLOW_INSECURE_HTTP are read at start-up, then the generated
# configuration is validated: see docs/reverse-proxy.md.
# API_UPSTREAM must be a name of this stack only (e.g. girdra-prod_api): the short
# alias `api` is shared with the other stacks on the `edge` network.
# NGINX_ENVSUBST_FILTER limits the substitution to the API_* variables and leaves
# the nginx variables untouched ($host, $uri, ...).
ENV API_UPSTREAM=api \
    NGINX_ENVSUBST_FILTER=^API_
COPY --chmod=755 15-girdra-realip.sh /docker-entrypoint.d/15-girdra-realip.sh
COPY --chmod=755 25-validate-nginx.sh /docker-entrypoint.d/25-validate-nginx.sh
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
USER nginx
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1:8080/healthz || exit 1
