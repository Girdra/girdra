#!/bin/sh
# Tests scripts/update.sh with a fake curl and a fake docker: no network, no container.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir "$work/bin"
cat >"$work/bin/curl" <<'CURL'
#!/bin/sh
# Last argument is the URL; -o FILE writes the body there.
out=
while [ "$#" -gt 1 ]; do
	case "$1" in -o) out=$2; shift ;; esac
	shift
done
case "$1" in
*/releases/latest) body="{\"tag_name\": \"v${FAKE_LATEST:?}\"}" ;;
*/compose.yaml) body="image: api:\${GIRDRA_VERSION:-${FAKE_LATEST}}" ;;
*/stack.yaml) body="image: api:\${GIRDRA_VERSION:?}" ;;
*) body=file ;;
esac
if [ -n "$out" ]; then printf '%s\n' "$body" >"$out"; else printf '%s\n' "$body"; fi
CURL
cat >"$work/bin/docker" <<'DOCKER'
#!/bin/sh
echo "docker $*" >>"$FAKE_LOG"
case "$*" in
"compose ps"*) echo "${FAKE_HEALTH:-healthy}" ;;
"compose images"*) echo sha256:image ;;
"image inspect"*) echo "${FAKE_LABEL:-}" ;;
"service inspect"*) echo "${FAKE_STATE:-completed}" ;;
esac
exit 0
DOCKER
chmod +x "$work/bin/curl" "$work/bin/docker"

export PATH="$work/bin:$PATH" FAKE_LOG="$work/log"
failures=0
expect() { # NAME CONDITION...
	name=$1
	shift
	if "$@"; then echo "ok   $name"; else echo "FAIL $name"; failures=$((failures + 1)); fi
}

install_dir() {
	dir=$(mktemp -d "$work/install.XXXXXX")
	mkdir "$dir/scripts"
	printf 'image: api:${GIRDRA_VERSION:-0.1.3}\n' >"$dir/compose.yaml"
	printf '#!/bin/sh\necho backup >>"$FAKE_LOG"\n' >"$dir/scripts/backup.sh"
	chmod +x "$dir/scripts/backup.sh"
	: >"$FAKE_LOG"
	echo "$dir"
}
update() { (cd "$dir" && "$root/scripts/update.sh" "$@"); }

dir=$(install_dir)
FAKE_LATEST=0.1.3 update --yes >"$work/out" 2>&1
expect 'same version does nothing' grep -q 'up to date' "$work/out"
expect 'same version starts nothing' test ! -s "$FAKE_LOG"

FAKE_LATEST=0.1.4 update --check >"$work/out" 2>&1 && code=0 || code=$?
expect '--check exits 10 when an update exists' test "$code" = 10

FAKE_LATEST=0.1.4 update --yes >"$work/out" 2>&1
expect 'update backs up before it pulls' sh -c "head -n 1 '$FAKE_LOG' | grep -qx backup"
expect 'update pulls and starts' sh -c "grep -q 'docker compose pull' '$FAKE_LOG' && grep -q 'docker compose up -d' '$FAKE_LOG'"
expect 'update writes the new file' grep -q 0.1.4 "$dir/compose.yaml"
expect 'update keeps the previous file' grep -q 0.1.3 "$dir/compose.yaml.previous"

dir=$(install_dir)
printf 'GIRDRA_VERSION=0.1.3\nOTHER=1\n' >"$dir/.env"
FAKE_LATEST=0.1.4 update --yes >/dev/null 2>&1
expect '.env version is changed' grep -qx 'GIRDRA_VERSION=0.1.4' "$dir/.env"
expect '.env other lines are kept' grep -qx 'OTHER=1' "$dir/.env"

dir=$(install_dir)
FAKE_LATEST=1.0.0 update --yes >"$work/out" 2>&1 && code=0 || code=$?
expect 'a new major version needs --to' test "$code" = 1
expect 'a new major version changes nothing' grep -q 0.1.3 "$dir/compose.yaml"
FAKE_LATEST=1.0.0 update --yes --to 1.0.0 >/dev/null 2>&1
expect '--to allows a new major version' grep -q 1.0.0 "$dir/compose.yaml"

dir=$(install_dir)
rm "$dir/scripts/backup.sh"
FAKE_LATEST=0.1.4 update --yes >"$work/out" 2>&1 && code=0 || code=$?
expect 'no backup script stops before any change' test "$code" = 1
expect 'no backup script keeps the file' grep -q 0.1.3 "$dir/compose.yaml"

dir=$(install_dir)
printf 'GIRDRA_STACK=demo\n' >"$dir/.env"
mv "$dir/compose.yaml" "$dir/stack.yaml"
printf 'image: api:${GIRDRA_VERSION:-0.1.3}\n' >"$dir/stack.yaml"
printf '#!/bin/sh\necho "backup of ${GIRDRA_STACK:-girdra}" >>"$FAKE_LOG"\n' >"$dir/backup.sh"
chmod +x "$dir/backup.sh"
FAKE_LATEST=0.1.4 update --swarm --yes >"$work/out" 2>&1
expect 'swarm backs up the stack named in .env' grep -q '^backup of demo$' "$FAKE_LOG"
expect 'swarm deploys the stack' grep -q 'docker stack deploy --with-registry-auth --detach=false -c stack.yaml demo' "$FAKE_LOG"
# The domain of the portal is routed by portal.yaml, only when the domain is set and the file is installed.
printf 'GIRDRA_STACK=demo\nGIRDRA_VERSION=0.1.4\nGIRDRA_PORTAL_DOMAIN=community.example.org\n' >"$dir/.env"
printf 'labels\n' >"$dir/portal.yaml"
: >"$FAKE_LOG"
FAKE_LATEST=0.1.5 update --swarm --yes >"$work/out" 2>&1 || { cat "$work/out"; exit 1; }
expect 'swarm deploys the portal file when the domain is set' grep -q 'docker stack deploy --with-registry-auth --detach=false -c stack.yaml -c portal.yaml demo' "$FAKE_LOG"
expect 'swarm keeps the previous portal file' test -f "$dir/portal.yaml.previous"
printf 'GIRDRA_STACK=demo\nGIRDRA_VERSION=0.1.5\n' >"$dir/.env"
: >"$FAKE_LOG"
FAKE_LATEST=0.1.6 update --swarm --yes >"$work/out" 2>&1
expect 'swarm ignores the portal file without a domain' grep -q 'detach=false -c stack.yaml demo' "$FAKE_LOG"
printf 'GIRDRA_STACK=demo\nGIRDRA_VERSION=0.1.6\n' >"$dir/.env"
FAKE_LATEST=0.1.5 FAKE_STATE=rollback_completed update --swarm --yes >"$work/out" 2>&1 && code=0 || code=$?
expect 'swarm reports a failed update' test "$code" = 1

# A floating tag: the version that runs is the label of the image.
floating_dir() {
	dir=$(install_dir)
	printf 'image: api:${GIRDRA_VERSION:-latest}\n' >"$dir/compose.yaml"
}

floating_dir
FAKE_LABEL=0.1.4 FAKE_LATEST=0.1.4 update --yes >"$work/out" 2>&1
expect 'a floating tag at the latest release is up to date' grep -q 'up to date' "$work/out"

floating_dir
FAKE_LABEL=0.1.3 FAKE_LATEST=0.1.4 update --yes >"$work/out" 2>&1
expect 'a floating tag behind the latest release is updated' grep -q 'docker compose pull' "$FAKE_LOG"
expect 'a floating tag creates no .env' test ! -f "$dir/.env"

floating_dir
FAKE_LABEL= FAKE_LATEST=0.1.4 update --yes >"$work/out" 2>&1
expect 'an unknown running version is updated' grep -q 'docker compose up -d' "$FAKE_LOG"

floating_dir
FAKE_LATEST=0.1.4 update --yes --to 0.1.2 >"$work/out" 2>&1
expect '--to pins the version in .env' grep -qx 'GIRDRA_VERSION=0.1.2' "$dir/.env"

[ "$failures" = 0 ] || { echo "$failures failed."; exit 1; }
echo 'update.sh: all tests passed.'
