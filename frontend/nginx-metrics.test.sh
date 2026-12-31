#!/bin/sh
set -eu

# Docker integration test: the web server never reaches the metrics port of the
# API, whatever the path. No host port is published.
dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp -d)
name="girdra-nginx-metrics-$$"
image=${GIRDRA_WEB_IMAGE:-nginx:1.30.7-alpine}
cleanup() {
  docker rm -f "$name-web" "$name-api" >/dev/null 2>&1 || true
  docker network rm "$name" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
docker network create "$name" >/dev/null

cat > "$tmp/api.conf" <<'EOT'
server {
    listen 8080;
    location / { return 200 "public:$request_uri"; }
}
server {
    listen 9090;
    location / { return 200 "girdra_build_info"; }
}
EOT

docker create --name "$name-web" --network "$name" \
  -e API_UPSTREAM="$name-api" -e 'NGINX_ENVSUBST_FILTER=^API_' \
  -e NGINX_ENVSUBST_TEMPLATE_DIR=/etc/nginx \
  "$image" >/dev/null
docker cp "$dir/nginx.conf.template" "$name-web:/etc/nginx/default.conf.template"
docker cp "$dir/15-girdra-realip.sh" "$name-web:/docker-entrypoint.d/15-girdra-realip.sh"
docker cp "$dir/25-validate-nginx.sh" "$name-web:/docker-entrypoint.d/25-validate-nginx.sh"
docker create --name "$name-api" --network "$name" --network-alias "$name-api" --no-healthcheck \
  --entrypoint nginx "$image" -g 'daemon off;' >/dev/null
docker cp "$tmp/api.conf" "$name-api:/etc/nginx/conf.d/default.conf"
docker start "$name-api" >/dev/null
docker start "$name-web" >/dev/null

fetch() {
  docker exec "$name-web" curl -sS --path-as-is --max-time 5 "$1" 2>&1 || true
}

attempts=0
until fetch 'http://127.0.0.1:8080/api/v1/items' | grep -q '^public:'; do
  attempts=$((attempts + 1))
  if [ "$attempts" -ge 40 ]; then
    docker logs "$name-web" >&2
    echo 'The web server does not answer.' >&2
    exit 1
  fi
  sleep 0.5
done

# The metrics port does answer inside the network: the checks below mean something.
fetch "http://$name-api:9090/metrics" | grep -q girdra_build_info || {
  echo 'The metrics port of the test API does not answer.' >&2
  exit 1
}

for path in /metrics /metrics/ /api/metrics /api/v1/metrics /api/../metrics /api/health/metrics \
  /oauth/metrics /.well-known/metrics /mcp/metrics /:9090/metrics; do
  if fetch "http://127.0.0.1:8080$path" | grep -q girdra_build_info; then
    echo "The web server exposes the metrics at $path." >&2
    exit 1
  fi
done
echo 'nginx metrics: OK'
