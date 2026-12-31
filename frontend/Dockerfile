# syntax=docker/dockerfile:1.7
FROM node:26-alpine AS build
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
# Node 26 n'embarque plus corepack : pnpm est installé via npm, à version figée.
RUN npm install --global pnpm@12.4.1
RUN --mount=type=cache,target=/root/.local/share/pnpm/store pnpm install --frozen-lockfile
COPY . .
# SHA court du commit, intégré au bundle (import.meta.env.VITE_APP_VERSION).
ARG GIT_SHA=dev
ARG VITE_SYNC_REPLICA_ENABLED=true
ENV VITE_APP_VERSION=${GIT_SHA} \
    VITE_SYNC_REPLICA_ENABLED=${VITE_SYNC_REPLICA_ENABLED}
RUN pnpm build

FROM nginx:1.31.0
# Mettre à jour les paquets de la distribution avant de réduire les privilèges.
RUN apt-get update \
    && apt-get upgrade -y \
    && apt-get install -y --no-install-recommends curl \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /var/cache/nginx /etc/nginx/conf.d \
    && chown -R nginx:nginx /var/cache/nginx /etc/nginx/conf.d /usr/share/nginx/html
COPY nginx-main.conf /etc/nginx/nginx.conf
# Le modèle est rendu au démarrage par l'entrypoint de l'image nginx (envsubst).
# En production, les CIDR réels du réseau edge Traefik sont obligatoires :
# l’entrypoint génère la liste de proxys confiables et valide la configuration.
# API_UPSTREAM doit être un nom propre à la stack (ex. girdra-prod_api) : l'alias
# court `api` est partagé avec les autres stacks sur le réseau `edge`.
# NGINX_ENVSUBST_FILTER limite la substitution aux variables API_* et laisse
# intactes les variables nginx ($host, $uri, ...).
ENV API_UPSTREAM=api \
    NGINX_ENVSUBST_FILTER=^API_
COPY --chmod=755 15-girdra-realip.sh /docker-entrypoint.d/15-girdra-realip.sh
COPY --chmod=755 25-validate-nginx.sh /docker-entrypoint.d/25-validate-nginx.sh
COPY nginx.conf.template /etc/nginx/templates/default.conf.template
COPY --from=build /app/dist /usr/share/nginx/html
USER nginx
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 CMD curl -fsS http://127.0.0.1:8080/healthz >/dev/null || exit 1
