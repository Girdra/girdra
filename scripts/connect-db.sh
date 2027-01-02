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

# The task sits on an overlay network, which the SSH host cannot route to, so the tunnel goes through the
# container: each connection runs a small relay inside the mongo task. The task changes at each deployment,
# so it is looked up every time.
if ! command -v socat >/dev/null 2>&1; then
  echo "socat is required on this machine (brew install socat)." >&2
  exit 1
fi

container=$(ssh "$CONNECT_DB_SSH_HOST" "docker ps -q -f name=${CONNECT_DB_STACK}_mongo | head -n 1")

if [ -z "$container" ]; then
  echo "No running ${CONNECT_DB_STACK}_mongo task found on that host." >&2
  exit 1
fi

cat <<INFO
Tunnel to ${CONNECT_DB_STACK}_mongo on 127.0.0.1:${port}. Press Ctrl-C to close it.

Connection string, without the password:
  mongodb://girdra@127.0.0.1:${port}/girdra?authSource=girdra&directConnection=true

The password is a secret of the mongo service (the api image has no shell tools):
  ssh ${CONNECT_DB_SSH_HOST} 'docker exec \$(docker ps -q -f name=${CONNECT_DB_STACK}_mongo | head -n 1) cat /run/girdra/app-password'
INFO

# The command is passed in the environment, so that no layer of quoting rewrites it.
CONNECT_DB_RELAY="docker exec -i ${container} bash -c 'exec 3<>/dev/tcp/127.0.0.1/27017; cat <&3 & cat >&3; kill \$! 2>/dev/null'"
export CONNECT_DB_SSH_HOST CONNECT_DB_RELAY

exec socat "TCP-LISTEN:${port},bind=127.0.0.1,reuseaddr,fork" 'SYSTEM:exec ssh "$CONNECT_DB_SSH_HOST" "$CONNECT_DB_RELAY"'
