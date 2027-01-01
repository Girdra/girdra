#!/bin/sh
# Tests scripts/setup-updates.sh in a temporary directory: no root, no systemd.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0
expect() {
	name=$1
	shift
	if "$@"; then echo "ok   $name"; else echo "FAIL $name"; failures=$((failures + 1)); fi
}

mkdir "$work/swarm"
cd "$work/swarm"
: >stack.yaml
printf 'GIRDRA_STACK=girdra\nGIRDRA_UPDATES_ENABLED=false\n' >.env

"$root/scripts/setup-updates.sh" --swarm --url https://girdra.example/ >"$work/out" 2>&1
expect 'the flag is turned on, once' test "$(grep -c '^GIRDRA_UPDATES_ENABLED=true$' .env)" = 1
expect 'other variables are kept' grep -q '^GIRDRA_STACK=girdra$' .env
token=$(sed -n 's/^GIRDRA_UPDATES_AGENT_TOKEN=//p' .env)
expect 'a token of 64 hex digits is made' test "${#token}" = 64
expect 'the agent file holds the address and the same token' \
	sh -c "grep -q '^GIRDRA_AGENT_URL=https://girdra.example\$' agent.env && grep -q '^GIRDRA_AGENT_TOKEN=$token\$' agent.env"
expect 'the token is not printed' sh -c "! grep -q '$token' '$work/out'"
expect 'the files are private' test "$(ls -l agent.env .env | cut -c1-10 | sort -u)" = '-rw-------'

"$root/scripts/setup-updates.sh" --swarm --url https://girdra.example >/dev/null 2>&1
expect 'running again keeps the token' grep -q "^GIRDRA_UPDATES_AGENT_TOKEN=$token\$" .env

mkdir "$work/compose"
cd "$work/compose"
: >compose.yaml
"$root/scripts/setup-updates.sh" --url http://localhost:8080 >/dev/null 2>&1
expect 'Compose uses the plain names' grep -q '^UPDATES_ENABLED=true$' .env

expect 'an address is required' sh -c "! '$root/scripts/setup-updates.sh' >/dev/null 2>&1"

[ "$failures" -eq 0 ] || { echo "$failures failure(s)"; exit 1; }
echo 'All setup-updates tests passed.'
