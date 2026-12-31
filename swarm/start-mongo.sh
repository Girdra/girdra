set -euo pipefail
umask 077
# The replica set member is named "mongo". On Docker Swarm that name resolves to the virtual address
# of the service, which MongoDB does not recognise as its own: make it resolve to this container.
# MongoDB listens on IPv4 only.
address=$(hostname -i | tr ' ' '\n' | grep -m1 -E '^[0-9]+(\.[0-9]+){3}$' || true)
[ -z "$address" ] || grep -q ' mongo$' /etc/hosts || printf '%s mongo\n' "$address" >>/etc/hosts
# secret FILE OWNER: creates a random secret once, readable by its owner only.
secret() {
  path=/run/girdra/$1
  [ ! -s "$path" ] || return 0
  head -c 32 /dev/urandom | od -An -v -tx1 | tr -d ' \n' >"$path.new"
  chown "$2" "$path.new"
  chmod 400 "$path.new"
  mv "$path.new" "$path"
}
secret replica-key mongodb
secret root-password root
secret app-password 65532
# The health check runs mongosh all the time: no log file for each run.
printf 'mongosh:\n  disableLogging: true\n  enableTelemetry: false\n' >/etc/mongosh.conf
# The replica set gives transactions and live events; its key turns access control on.
exec docker-entrypoint.sh mongod --quiet --bind_ip_all --replSet rs0 --keyFile /run/girdra/replica-key

