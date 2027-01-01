#!/bin/sh
# Carries out the deployment that the owner requested from the app. Run it on the host, from a systemd timer
# (see docs/updates.md): it asks the API whether a deployment is pending and, if so, runs scripts/update.sh
# (backup, new files, new images, health check) and reports the outcome to the app.
#   scripts/update-agent.sh [--swarm]
# Run it in the directory of compose.yaml (or of stack.yaml with --swarm), as scripts/update.sh.
#   GIRDRA_AGENT_URL     address of the API, such as https://girdra.example (required)
#   GIRDRA_AGENT_TOKEN   the UPDATES_AGENT_TOKEN of the API (required); GIRDRA_AGENT_TOKEN_FILE reads it from a file
#   GIRDRA_UPDATE_SCRIPT path of update.sh, by default next to this script
# Nothing runs when no deployment is pending, so the timer can fire every minute.
set -eu

fail() {
	echo "$1" >&2
	exit 1
}

swarm=
case "${1:-}" in
'') ;;
--swarm) swarm=--swarm ;;
*) fail 'Usage: scripts/update-agent.sh [--swarm]' ;;
esac

url=${GIRDRA_AGENT_URL:-}
[ -n "$url" ] || fail 'Set GIRDRA_AGENT_URL.'
url=${url%/}
token=${GIRDRA_AGENT_TOKEN:-}
if [ -z "$token" ] && [ -n "${GIRDRA_AGENT_TOKEN_FILE:-}" ]; then token=$(cat "$GIRDRA_AGENT_TOKEN_FILE"); fi
[ -n "$token" ] || fail 'Set GIRDRA_AGENT_TOKEN or GIRDRA_AGENT_TOKEN_FILE.'

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
updater=${GIRDRA_UPDATE_SCRIPT:-$here/update.sh}
[ -x "$updater" ] || fail "$updater not found or not executable."

# The token goes through a file read by curl, never through the command line, where `ps` shows it.
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
umask 077
printf 'header = "Authorization: Bearer %s"\n' "$token" >"$work/curl.conf"
api() { curl -fsS --proto '=https,http' --max-time 30 -K "$work/curl.conf" "$@"; }

json_escape() { printf '%s' "$1" | tr '\n\r\t' '   ' | sed 's/\\/\\\\/g; s/"/\\"/g'; }

# The API restarts during a deployment: the report is retried for a few minutes.
report() { # STATUS MESSAGE
	body=$(printf '{"status":"%s","message":"%s"}' "$1" "$(json_escape "$2")")
	attempts=0
	until api -X POST -H 'Content-Type: application/json' -d "$body" "$url/api/agent/updates/report" >/dev/null 2>&1; do
		attempts=$((attempts + 1))
		[ "$attempts" -lt 60 ] || { echo 'The report could not be delivered.' >&2; return 1; }
		sleep 5
	done
}

answer=$(api "$url/api/agent/updates") || fail 'The API does not answer: check GIRDRA_AGENT_URL and the token.'
case "$answer" in
*'"pending":true'*) ;;
*) exit 0 ;;
esac
version=$(printf '%s' "$answer" | sed -n 's/.*"version":"\([^"]*\)".*/\1/p')

report running "Deployment of ${version:-the latest release} started." || true

log=$work/update.log
# shellcheck disable=SC2086 # $swarm is empty or one flag
if "$updater" $swarm --yes >"$log" 2>&1; then
	report done "$(tail -n 1 "$log")"
else
	# The last lines tell why: the backup, the download, the health check.
	report failed "$(tail -n 3 "$log")" || true
	cat "$log" >&2
	exit 1
fi
