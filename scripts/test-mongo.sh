#!/bin/sh
# Runs the MongoDB integration tests on a disposable replica set.
# Extra arguments go to `go test`, for example: scripts/test-mongo.sh -run TestMongo ./internal/platform/mongo
set -eu

ROOT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
MONGO_IMAGE=${MONGO_IMAGE:-mongo:9.0.9}

container=$(docker run --detach --rm --tmpfs /data/db --publish 127.0.0.1::27017 \
  "$MONGO_IMAGE" mongod --replSet rs0 --bind_ip_all)
trap 'docker rm --force "$container" >/dev/null 2>&1 || true' EXIT INT TERM

attempts=0
until docker exec "$container" mongosh --quiet --eval '
  try { rs.status() } catch (e) { rs.initiate({ _id: "rs0", members: [{ _id: 0, host: "127.0.0.1:27017" }] }) }
  if (!db.hello().isWritablePrimary) quit(1)' >/dev/null 2>&1; do
  attempts=$((attempts + 1))
  [ "$attempts" -lt 60 ] || { echo "MongoDB did not become ready" >&2; exit 1; }
  sleep 1
done

address=$(docker port "$container" 27017/tcp | head -n 1)
[ "$#" -gt 0 ] || set -- ./...

cd "$ROOT_DIR"
GIRDRA_MONGO_INTEGRATION_URI="mongodb://${address}/?replicaSet=rs0&directConnection=true" \
  go test -count=1 "$@"
