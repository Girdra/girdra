#!/bin/sh
# Opens a temporary SSH tunnel to the MongoDB of a Swarm stack. Stop it with Ctrl-C.
# The host and the stack come from .connect-db.env, which Git ignores.
set -eu

cd "$(dirname "$0")/.."

config=${CONNECT_DB_CONFIG:-./.connect-db.env}

if [ ! -f "$config" ]; then
  echo "Missing $config: copy .connect-db.env.example to .connect-db.env and fill it in." >&2
  exit 1
fi

# shellcheck disable=SC1090
. "$config"

: "${CONNECT_DB_SSH_HOST:?CONNECT_DB_SSH_HOST is empty in $config}"
: "${CONNECT_DB_STACK:?CONNECT_DB_STACK is empty in $config}"
port=${CONNECT_DB_LOCAL_PORT:-27018}

case "$CONNECT_DB_STACK" in
  *[!A-Za-z0-9_-]*) echo "CONNECT_DB_STACK may only contain letters, digits, - and _." >&2; exit 1 ;;
esac

case "$port" in
  '' | *[!0-9]*) echo "CONNECT_DB_LOCAL_PORT must be a number." >&2; exit 1 ;;
esac

# The IP of the task changes at each deployment, so it is looked up every time.
address=$(ssh "$CONNECT_DB_SSH_HOST" \
  "docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}} {{end}}' \$(docker ps -q -f name=${CONNECT_DB_STACK}_mongo | head -n 1)" |
  awk '{print $1}')

if [ -z "$address" ]; then
  echo "No running ${CONNECT_DB_STACK}_mongo task found on that host." >&2
  exit 1
fi

cat <<INFO
Tunnel to ${CONNECT_DB_STACK}_mongo on 127.0.0.1:${port}. Press Ctrl-C to close it.

Connection string, without the password:
  mongodb://girdra@127.0.0.1:${port}/girdra?authSource=girdra&directConnection=true

The password is in the secret of the api service:
  ssh ${CONNECT_DB_SSH_HOST} "docker exec \$(docker ps -q -f name=${CONNECT_DB_STACK}_api | head -n 1) cat /run/girdra/app-password"
INFO

exec ssh -N -o ExitOnForwardFailure=yes -L "127.0.0.1:${port}:${address}:27017" "$CONNECT_DB_SSH_HOST"
