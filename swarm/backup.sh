#!/bin/sh
# Saves an installation made with swarm/stack.yaml: MongoDB, the attachments and the settings key.
#   swarm/backup.sh [DIRECTORY]      default: backups, next to this script
# Run it on the manager that holds the volumes. The API stops during the copy, so that the database and
# the files match. See docs/swarm.md.
set -eu
umask 077

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
stack=${GIRDRA_STACK:-girdra}
directory=${1:-$here/backups}
mkdir -p "$directory"
directory=$(CDPATH= cd -- "$directory" && pwd)
archive=$directory/girdra-$(date -u +%Y%m%dT%H%M%SZ).tar.gz

api=${stack}_api
image=$(docker service inspect "${stack}_mongo" --format '{{.Spec.TaskTemplate.ContainerSpec.Image}}')
version=$(docker service inspect "$api" --format '{{.Spec.TaskTemplate.ContainerSpec.Image}}')
version=${version%%@*}
tag=${version##*:}
# The tag can be `latest`: the archive records the version of the image that runs.
version=$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.version"}}' "$version" 2>/dev/null || true)
version=${version:-$tag}
replicas=$(docker service inspect "$api" --format '{{.Spec.Mode.Replicated.Replicas}}')

finish() {
	rm -f "$archive.partial"
	docker service scale --detach "$api=$replicas" >/dev/null
}
trap finish EXIT
trap 'exit 1' HUP INT TERM

docker service scale --detach "$api=0" >/dev/null
while [ -n "$(docker ps --quiet --filter "label=com.docker.swarm.service.name=$api")" ]; do sleep 1; done

# shellcheck disable=SC2016 # expanded in the container
docker run --rm -i --network "${stack}_database" \
	-v "${stack}_mongo-secrets:/run/girdra:ro" -v "${stack}_keys:/data/keys:ro" -v "${stack}_files:/data/files:ro" \
	-e GIRDRA_VERSION="$version" --entrypoint bash "${image%%@*}" -euo pipefail -c '
	umask 077
	[ -s /data/keys/settings.key ] || { echo "Nothing to back up: this installation has never started." >&2; exit 1; }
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
