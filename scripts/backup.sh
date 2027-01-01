#!/bin/sh
# Saves an installation made with compose.yaml: MongoDB, the attachments and the settings key.
#   scripts/backup.sh [DIRECTORY]      default: backups, next to compose.yaml
# The API stops during the copy, so that the database and the files match. See docs/install.md.
set -eu
umask 077

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
directory=${1:-$root/backups}
mkdir -p "$directory"
directory=$(CDPATH= cd -- "$directory" && pwd)
archive=$directory/girdra-$(date -u +%Y%m%dT%H%M%SZ).tar.gz
cd "$root"

compose() { docker compose --progress quiet "$@"; }

running=$(compose ps --quiet api)
finish() {
	rm -f "$archive.partial"
	[ -z "$running" ] || compose start api
}
trap finish EXIT
trap 'exit 1' HUP INT TERM

[ -z "$running" ] || compose stop api

# The tag can be `latest`: the archive records the version of the image that runs.
version=$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.version"}}' \
	"$(compose images --quiet api | head -n 1)" 2>/dev/null || true)
if [ -n "$version" ]; then set -- -e "GIRDRA_VERSION=$version"; else set --; fi

# Runs in the "backup" service. The archive goes to the standard output.
# shellcheck disable=SC2016 # expanded in the container
compose run --rm -T "$@" backup '
	umask 077
	if [ ! -s /data/keys/settings.key ]; then
		# Leave new volumes usable by the API.
		chown 65532:65532 /data/files /data/keys
		echo "Nothing to back up: this installation has never started." >&2
		exit 1
	fi
	work=$(mktemp -d)
	password=$(cat /run/girdra/app-password)
	echo "uri: mongodb://girdra:$password@mongo/girdra?authSource=girdra&replicaSet=rs0" >"$work/login"
	mongodump --quiet --config "$work/login" --archive="$work/mongodb.archive"
	echo "$GIRDRA_VERSION" >"$work/version"
	tar -czf - -C "$work" version mongodb.archive -C /data keys files
' </dev/null >"$archive.partial"
gzip -t "$archive.partial"
mv "$archive.partial" "$archive"

echo "Backup: $archive"
echo 'WARNING: it holds all the data AND the key that decrypts the stored passwords and tokens.' >&2
echo 'Anyone who can read this file controls the instance: encrypt it before you copy it elsewhere.' >&2
