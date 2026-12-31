#!/bin/sh
set -eu

# Test d’intégration Docker : le DNS de l’API apparaît après le démarrage du web,
# puis change d’adresse. Aucun port de l’hôte n’est exposé.
dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp -d)
name="girdra-nginx-dns-$$"
image=${GIRDRA_WEB_IMAGE:-nginx:1.30.7-alpine}
cleanup() {
  docker rm -f "$name-web" "$name-api1" "$name-api2" >/dev/null 2>&1 || true
  docker network rm "$name" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
docker network create "$name" >/dev/null
for version in 1 2; do
  cat > "$tmp/api$version.conf" <<EOF
server {
    listen 8080;
    location / { return 200 "version$version:\$request_uri"; }
}
EOF
done

if [ -n "${GIRDRA_WEB_IMAGE:-}" ]; then
  # Vérifie aussi l’entrypoint et la configuration réellement embarqués dans l’image.
  docker create --name "$name-web" --network "$name" \
    -e APP_ENV=production -e API_UPSTREAM=girdra-preprod_api \
    -e TRUSTED_PROXIES=127.0.0.1/32 "$image" >/dev/null
else
  docker create --name "$name-web" --network "$name" \
    -e API_UPSTREAM=girdra-preprod_api -e 'NGINX_ENVSUBST_FILTER=^API_' \
    -e NGINX_ENVSUBST_TEMPLATE_DIR=/etc/nginx \
    "$image" >/dev/null
  docker cp "$dir/nginx.conf.template" "$name-web:/etc/nginx/default.conf.template"
  docker cp "$dir/15-girdra-realip.sh" "$name-web:/docker-entrypoint.d/15-girdra-realip.sh"
  docker cp "$dir/25-validate-nginx.sh" "$name-web:/docker-entrypoint.d/25-validate-nginx.sh"
fi
docker start "$name-web" >/dev/null

# Copier via l’API Docker fonctionne aussi lorsque le runner monte le socket
# de l’hôte sans partager son /tmp avec le daemon.
start_api() {
  version=$1
  docker create --name "$name-api$version" --network "$name" --network-alias girdra-preprod_api --no-healthcheck \
    --entrypoint nginx "$image" -g 'daemon off;' >/dev/null
  docker cp "$tmp/api$version.conf" "$name-api$version:/etc/nginx/conf.d/default.conf"
  docker start "$name-api$version" >/dev/null
}

wait_for() {
  path=$1 expected=$2
  attempts=0
  while [ "$attempts" -lt 40 ]; do
    if [ "$(docker inspect --format '{{.State.Running}}' "$name-web")" != true ]; then
      docker logs "$name-web" >&2
      echo 'Le web a quitté au démarrage.' >&2
      return 1
    fi
    result=$(docker exec "$name-web" curl -fsS --max-time 2 "http://127.0.0.1:8080$path" 2>/dev/null || true)
    [ "$result" != "$expected" ] || return 0
    attempts=$((attempts + 1))
    sleep 1
  done
  docker logs "$name-web" >&2
  echo "Réponse attendue : $expected ; reçue : $result" >&2
  return 1
}
wait_for /healthz ok
start_api 1
wait_for '/api/health?probe=1' 'version1:/health?probe=1'
wait_for '/api/v1/items?probe=1' 'version1:/api/v1/items?probe=1'
start_api 2
docker rm -f "$name-api1" >/dev/null
wait_for '/api/v1/items?probe=2' 'version2:/api/v1/items?probe=2'
echo 'Résolution DNS Nginx validée.'
