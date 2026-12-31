#!/bin/sh
set -eu

# Test d’intégration Docker : le JSON de l’API et les assets texte sont compressés,
# le flux SSE et les réponses OAuth ne le sont pas. Aucun port de l’hôte n’est exposé.
dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp -d)
name="girdra-nginx-gzip-$$"
image=${GIRDRA_WEB_IMAGE:-nginx:1.30.7-alpine}
cleanup() {
  docker logs "$name-api" 2>&1 | tail -5 >&2 || true
  docker rm -f "$name-web" "$name-api" >/dev/null 2>&1 || true
  docker network rm "$name" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
docker network create "$name" >/dev/null

# 20 Kio de JSON répétitif, servis en fichier (nginx limite la taille d’un paramètre `return`).
awk 'BEGIN { printf "["; for (i = 0; i < 400; i++) printf "%s{\"title\":\"Carte %d\",\"status\":\"Backlog\"}", (i ? "," : ""), i; printf "]" }' > "$tmp/payload.json"
cp "$tmp/payload.json" "$tmp/payload.dat"
cat > "$tmp/api.conf" <<'EOT'
server {
    listen 8080;
    location = /api/v1/items { default_type application/json; alias /srv/payload.json; }
    location = /api/v1/events { default_type text/event-stream; alias /srv/payload.dat; }
    location = /oauth/token { default_type application/json; alias /srv/payload.json; }
}
EOT

docker create --name "$name-web" --network "$name" \
  -e API_UPSTREAM="$name-api" -e 'NGINX_ENVSUBST_FILTER=^API_' \
  -e NGINX_ENVSUBST_TEMPLATE_DIR=/etc/nginx \
  "$image" >/dev/null
docker cp "$dir/nginx.conf.template" "$name-web:/etc/nginx/default.conf.template"
docker cp "$dir/15-girdra-realip.sh" "$name-web:/docker-entrypoint.d/15-girdra-realip.sh"
docker create --name "$name-api" --network "$name" --network-alias "$name-api" --no-healthcheck \
  --entrypoint nginx "$image" -g 'daemon off;' >/dev/null
docker cp "$tmp/api.conf" "$name-api:/etc/nginx/conf.d/default.conf"
docker cp "$tmp/payload.json" "$name-api:/srv/payload.json"
docker cp "$tmp/payload.dat" "$name-api:/srv/payload.dat"
docker start "$name-api" >/dev/null
docker start "$name-web" >/dev/null

headers() {
  docker exec "$name-web" wget -q -S -O /dev/null --header 'Accept-Encoding: gzip' "http://127.0.0.1:8080$1" 2>&1 || true
}

attempts=0
until headers /api/v1/items | grep -qi 'HTTP/1.1 200'; do
  attempts=$((attempts + 1))
  if [ "$attempts" -ge 40 ]; then
    docker logs "$name-web" >&2
    echo 'Le web ne répond pas.' >&2
    exit 1
  fi
  sleep 0.5
done

headers /api/v1/items | grep -qi 'Content-Encoding: gzip' || { echo 'Le JSON de l’API n’est pas compressé.' >&2; exit 1; }
headers /api/v1/items | grep -qi 'Vary: Accept-Encoding' || { echo 'Vary: Accept-Encoding manquant.' >&2; exit 1; }
if headers /api/v1/events | grep -qi 'Content-Encoding'; then
  echo 'Le flux SSE ne doit pas être compressé.' >&2
  exit 1
fi
if headers /oauth/token | grep -qi 'Content-Encoding'; then
  echo 'Les réponses OAuth ne doivent pas être compressées.' >&2
  exit 1
fi
echo 'nginx gzip : OK'
