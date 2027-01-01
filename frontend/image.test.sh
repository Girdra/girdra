#!/bin/sh
set -eu

# Docker integration test: the web image builds, starts as the unprivileged user, becomes healthy (its own
# HEALTHCHECK, which uses no tool that the image lacks), serves the page and stays small.
dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
name="girdra-web-image-$$"
cleanup() {
  docker logs "$name" 2>&1 | tail -5 >&2 || true
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker image rm -f "$name" >/dev/null 2>&1 || true
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

docker build --quiet --tag "$name" "$dir" >/dev/null
docker run -d --name "$name" -e API_UPSTREAM=127.0.0.1 "$name" >/dev/null

attempts=0
until [ "$(docker inspect --format '{{.State.Health.Status}}' "$name")" = healthy ]; do
  attempts=$((attempts + 1))
  [ "$attempts" -lt 40 ] || { echo 'The web image did not become healthy.' >&2; exit 1; }
  sleep 1
done

user=$(docker exec "$name" id -un)
[ "$user" = nginx ] || { echo "The web image runs as $user, not nginx." >&2; exit 1; }
docker exec "$name" wget -q -O - http://127.0.0.1:8080/ | grep -qi '<div id="app"' \
  || { echo 'The page of the web image is not served.' >&2; exit 1; }

bytes=$(docker image inspect --format '{{.Size}}' "$name")
limit=$((150 * 1024 * 1024))
[ "$bytes" -le "$limit" ] || { echo "The web image weighs $bytes bytes (limit $limit)." >&2; exit 1; }
echo 'web image: ok'
