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

swarm= check= target= yes=
while [ "$#" -gt 0 ]; do
	case "$1" in
	--swarm) swarm=1 ;;
	--check) check=1 ;;
	--yes) yes=1 ;;
	--to)
		[ "$#" -ge 2 ] || fail '--to needs a version.'
		target=${2#v}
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

is_version() { printf '%s' "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$'; }

# The version that the installation starts: .env wins over the default written in the file.
current=
if [ -f .env ]; then current=$(sed -n 's/^GIRDRA_VERSION=//p' .env | tail -n 1); fi
if [ -z "$current" ]; then current=$(sed -n 's/.*GIRDRA_VERSION:-\([^}]*\)}.*/\1/p' "$file" | head -n 1); fi
is_version "$current" || fail "Cannot read the current version from .env or $file."

if [ -z "$target" ]; then
	# /releases/latest never returns a prerelease or a draft.
	target=$(curl -fsS --proto '=https,http' "$api/releases/latest" | sed -n 's/.*"tag_name": *"v\{0,1\}\([^"]*\)".*/\1/p' | head -n 1)
	is_version "$target" || fail 'Cannot read the latest release.'
	# A new major version can need a manual step: it is never installed without --to.
	if [ "${target%%.*}" != "${current%%.*}" ]; then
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
	for extra in start-mongo.sh check-mongo.js; do
		[ ! -f "$extra" ] || { cp "$extra" "$extra.previous"; cp "$work/$extra" "$extra"; }
	done
fi

# An explicit version in .env would override the new default.
if [ -f .env ] && grep -q '^GIRDRA_VERSION=' .env; then
	sed "s/^GIRDRA_VERSION=.*/GIRDRA_VERSION=$target/" .env >"$work/env"
	cat "$work/env" >.env
fi

rollback() {
	echo "Going back needs the backup made above: restore it with scripts/restore.sh (Compose) or read docs/swarm.md (Swarm)," >&2
	echo "then put back $file.previous and GIRDRA_VERSION=$current." >&2
}

if [ -n "$swarm" ]; then
	set -a
	[ ! -f .env ] || . ./.env
	set +a
	stack=${GIRDRA_STACK:-girdra}
	docker stack deploy --with-registry-auth --detach=false -c stack.yaml "$stack" || { rollback; exit 1; }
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
