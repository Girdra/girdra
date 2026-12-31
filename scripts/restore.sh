#!/bin/sh
# Restores an archive of scripts/backup.sh, then starts Girdra.
#   scripts/restore.sh [--replace] ARCHIVE
# --replace is needed when the installation already holds data: all of it is deleted.
# See docs/install.md.
set -eu

fail() {
	echo "$1" >&2
	exit 1
}

replace=
if [ "${1:-}" = --replace ]; then
	replace=1
	shift
fi
[ "$#" = 1 ] || fail 'Usage: scripts/restore.sh [--replace] ARCHIVE'

# Read the whole archive before anything is deleted.
content=$(gzip -dc -- "$1" | tar -tf -) || fail "$1 is not a readable archive."
gzip -t -- "$1" || fail "$1 is damaged."
for name in version mongodb.archive keys/settings.key; do
	printf '%s\n' "$content" | grep -qx "$name" || fail "$1 is not a Girdra backup: $name is missing."
done
exec <"$1"

cd "$(dirname -- "$0")/.."

compose() { docker compose --progress quiet "$@"; }

if [ -z "$replace" ]; then
	# shellcheck disable=SC2016 # expanded in the container
	compose run --rm -T --no-deps backup '
		# Leave new volumes usable by the API.
		chown 65532:65532 /data/files /data/keys
		[ -e /data/keys/settings.key ] || exit 0
		echo "This installation already holds data. Add --replace to delete it and restore the archive." >&2
		exit 1
	' </dev/null
fi

compose stop api
trap '[ $? = 0 ] || echo "The restoration did not finish: run the same command again with --replace." >&2' EXIT
trap 'exit 1' HUP INT TERM

# Runs in the "backup" service. The archive comes from the standard input.
# shellcheck disable=SC2016 # expanded in the container
compose run --rm -T backup '
	umask 077
	# The tar of this image needs Linux 5.6: check it before anything is deleted.
	mkdir -p /tmp/from/a/b /tmp/to
	tar -cf - -C /tmp/from a | tar -xf - -C /tmp/to || { echo "Nothing was deleted: tar does not work on this system." >&2; exit 1; }
	find /data/files /data/keys -mindepth 1 -delete
	tar -xzpf - --numeric-owner -C /data
	mongosh --quiet --norc "mongodb://mongo/girdra?replicaSet=rs0" --eval "
		db.auth(\"girdra\", require(\"fs\").readFileSync(\"/run/girdra/app-password\", \"utf8\"))
		db.dropDatabase()" >/dev/null
	password=$(cat /run/girdra/app-password)
	echo "uri: mongodb://girdra:$password@mongo/?authSource=girdra&replicaSet=rs0" >/tmp/login
	mongorestore --quiet --config /tmp/login --stopOnError --archive=/data/mongodb.archive
	echo "Restored a backup of version $(cat /data/version)."
'
docker compose up -d
