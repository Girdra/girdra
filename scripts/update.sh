#!/bin/sh
# Updates an installation to a released version: backup, new files, new images, wait for the API to be healthy.
#   scripts/update.sh [--swarm] [--check] [--to VERSION] [--yes]
# Run it in the directory of compose.yaml (or of stack.yaml with --swarm). Nothing runs in a container, and the
# script needs no clone of the repository: it downloads the files of the release it installs. It can run by
# hand, from cron or from a systemd timer (--yes skips the question). See docs/install.md.
#   --check     only tells whether a newer version exists (exit 0: up to date, 10: update available)
#   --to        install this version instead of the latest stable release, even across a major version
#   --yes       do not ask for confirmation
# GIRDRA_UPDATE_REPOSITORY (default Girdra/girdra) and GIRDRA_UPDATE_API / GIRDRA_UPDATE_RAW change where the
# release and its files are read from, for a fork or a test.
set -eu

fail() {
	echo "$1" >&2
	exit 1
}

swarm= check= target= yes= explicit=
while [ "$#" -gt 0 ]; do
	case "$1" in
	--swarm) swarm=1 ;;
	--check) check=1 ;;
	--yes) yes=1 ;;
	--to)
		[ "$#" -ge 2 ] || fail '--to needs a version.'
		target=${2#v}
		explicit=1
		shift
		;;
	*) fail 'Usage: scripts/update.sh [--swarm] [--check] [--to VERSION] [--yes]' ;;
	esac
	shift
done

repository=${GIRDRA_UPDATE_REPOSITORY:-Girdra/girdra}
api=${GIRDRA_UPDATE_API:-https://api.github.com/repos/$repository}
raw=${GIRDRA_UPDATE_RAW:-https://raw.githubusercontent.com/$repository}

if [ -n "$swarm" ]; then file=stack.yaml; else file=compose.yaml; fi
[ -f "$file" ] || fail "$file not found: run this script in the directory of the installation."

# The stack is named in .env: backup.sh and the checks below read it from the environment, which a timer or
# a plain shell does not fill.
if [ -n "$swarm" ] && [ -f .env ]; then
	set -a
	. ./.env
	set +a
fi

is_version() { printf '%s' "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'; }

# The tag that the installation starts: .env wins over the default written in the file. It can be exact, or
# floating (`latest`, 0.5): the images then move at each pull.
tag=
if [ -f .env ]; then tag=$(sed -n 's/^GIRDRA_VERSION=//p' .env | tail -n 1); fi
if [ -z "$tag" ]; then tag=$(sed -n 's/.*GIRDRA_VERSION:-\([^}]*\)}.*/\1/p' "$file" | head -n 1); fi
[ -n "$tag" ] || fail "Cannot read the version from .env or $file."

# The version that runs: the tag when it is exact, else the label of the image that is there.
if is_version "$tag"; then
	current=$tag
else
	if [ -n "$swarm" ]; then
		image=$(docker service inspect "${GIRDRA_STACK:-girdra}_api" --format '{{.Spec.TaskTemplate.ContainerSpec.Image}}' 2>/dev/null || true)
		image=${image%%@*}
	else
		image=$(docker compose images --quiet api 2>/dev/null | head -n 1)
	fi
	current=
	[ -z "$image" ] || current=$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.version"}}' "$image" 2>/dev/null || true)
	is_version "$current" || current=unknown
fi

if [ -z "$target" ]; then
	# /releases/latest never returns a prerelease or a draft.
	target=$(curl -fsS --proto '=https,http' "$api/releases/latest" | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n 1)
	is_version "$target" || fail 'Cannot read the latest release.'
	# A new major version can need a manual step: it is never installed without --to.
	if [ "$current" != unknown ] && [ "${target%%.*}" != "${current%%.*}" ]; then
		fail "Version $target is a new major version. Read its release notes, then run: scripts/update.sh --to $target"
	fi
fi
is_version "$target" || fail "$target is not a version."

# Compare MAJOR.MINOR.PATCH numerically (a prerelease suffix is ignored).
newer() {
	a=${1%%-*} b=${2%%-*}
	[ "$a" != "$b" ] || return 1
	[ "$(printf '%s\n%s\n' "$a" "$b" | sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1)" = "$b" ]
}

if [ "$current" = unknown ]; then
	newer() { return 0; }
fi

if [ "$current" = "$target" ]; then
	echo "Girdra is up to date ($current)."
	exit 0
fi
if [ -n "$check" ]; then
	if newer "$current" "$target"; then
		echo "Update available: $current -> $target."
		exit 10
	fi
	echo "Girdra $current is newer than the latest release ($target)."
	exit 0
fi
if ! newer "$current" "$target" && [ -z "$yes" ]; then
	echo "Version $target is older than $current: migrations only go forward, see docs/install.md." >&2
fi

echo "Update: $current -> $target"
if [ -z "$yes" ]; then
	printf 'Continue? [y/N] '
	read -r answer
	case "$answer" in y | Y | yes) ;; *) fail 'Cancelled.' ;; esac
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
fetch() { curl -fsS --proto '=https,http' -o "$work/$(basename "$1")" "$raw/v$target/$1"; }

# Download everything before anything changes.
if [ -n "$swarm" ]; then
	fetch swarm/stack.yaml
	fetch swarm/start-mongo.sh
	fetch swarm/check-mongo.js
	# Releases before the portal domain have no such file: the update goes on without it.
	fetch swarm/portal.yaml || rm -f "$work/portal.yaml"
else
	fetch compose.yaml
fi

# The backup is the way back: stop when it fails.
if [ -n "$swarm" ]; then
	[ -x swarm/backup.sh ] || [ -x ./backup.sh ] || fail 'backup.sh not found.'
	if [ -x ./backup.sh ]; then ./backup.sh; else swarm/backup.sh; fi
else
	[ -x scripts/backup.sh ] || fail 'scripts/backup.sh not found.'
	scripts/backup.sh
fi

cp "$file" "$file.previous"
cp "$work/$file" "$file"
if [ -n "$swarm" ]; then
	for extra in start-mongo.sh check-mongo.js portal.yaml; do
		[ ! -f "$extra" ] || [ ! -f "$work/$extra" ] || { cp "$extra" "$extra.previous"; cp "$work/$extra" "$extra"; }
	done
fi

# A version written in .env overrides the default of the file, and so does a version asked with --to. A floating
# tag left alone needs nothing: the new pull brings the release.
if [ -f .env ] && grep -q '^GIRDRA_VERSION=' .env; then
	if is_version "$tag" || [ -n "$explicit" ]; then
		sed "s/^GIRDRA_VERSION=.*/GIRDRA_VERSION=$target/" .env >"$work/env"
		cat "$work/env" >.env
	fi
elif [ -n "$explicit" ]; then
	printf 'GIRDRA_VERSION=%s\n' "$target" >>.env
fi

rollback() {
	echo "Going back needs the backup made above: restore it with scripts/restore.sh (Compose) or read docs/swarm.md (Swarm)," >&2
	echo "then put back $file.previous and GIRDRA_VERSION=$tag." >&2
}

if [ -n "$swarm" ]; then
	set -a
	[ ! -f .env ] || . ./.env
	set +a
	stack=${GIRDRA_STACK:-girdra}
	files='-c stack.yaml'
	# The domain of the public portal is routed by an optional file, used when the domain is set.
	if [ -n "${GIRDRA_PORTAL_DOMAIN:-}" ] && [ -f portal.yaml ]; then files='-c stack.yaml -c portal.yaml'; fi
	# shellcheck disable=SC2086
	docker stack deploy --with-registry-auth --detach=false $files "$stack" || { rollback; exit 1; }
	state=$(docker service inspect "${stack}_api" --format '{{if .UpdateStatus}}{{.UpdateStatus.State}}{{end}}')
	case "$state" in
	completed | '') ;;
	*)
		echo "The update of ${stack}_api ended as: $state." >&2
		rollback
		exit 1
		;;
	esac
else
	docker compose pull || { rollback; exit 1; }
	docker compose up -d || { rollback; exit 1; }
	attempts=0
	until [ "$(docker compose ps --format '{{.Health}}' api)" = healthy ]; do
		attempts=$((attempts + 1))
		if [ "$attempts" -ge 120 ]; then
			echo 'The API is not healthy after 10 minutes: docker compose logs api' >&2
			rollback
			exit 1
		fi
		sleep 5
	done
fi

echo "Girdra $target is running."
