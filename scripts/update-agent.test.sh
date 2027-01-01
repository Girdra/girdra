#!/bin/sh
# Tests scripts/update-agent.sh with a fake curl and a fake update.sh: no network, no container.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir "$work/bin"
cat >"$work/bin/curl" <<'CURL'
#!/bin/sh
# Answers the poll with $FAKE_POLL and records what is posted, and the token file that curl reads.
url= data=
while [ "$#" -gt 0 ]; do
	case "$1" in
	-K) grep -q 'Bearer secret-token' "$2" && echo token-ok >>"$FAKE_LOG" ;;
	-d) data=$2; shift ;;
	-X | -H | --max-time | --proto) shift ;;
	-*) ;;
	*) url=$1 ;;
	esac
	shift
done
case "$url" in
*/report) echo "report $data" >>"$FAKE_LOG" ;;
*) printf '%s' "$FAKE_POLL" ;;
esac
CURL
cat >"$work/update.sh" <<'UPDATE'
#!/bin/sh
echo "update $*" >>"$FAKE_LOG"
echo 'Girdra 0.6.0 is running.'
[ "${FAKE_UPDATE_FAIL:-}" = "" ] || { echo 'health check failed "api"' >&2; exit 1; }
UPDATE
chmod +x "$work/bin/curl" "$work/update.sh"

export PATH="$work/bin:$PATH" FAKE_LOG="$work/log"
export GIRDRA_AGENT_URL=https://girdra.example GIRDRA_AGENT_TOKEN=secret-token GIRDRA_UPDATE_SCRIPT="$work/update.sh"
failures=0
expect() { # NAME CONDITION...
	name=$1
	shift
	if "$@"; then echo "ok   $name"; else echo "FAIL $name"; failures=$((failures + 1)); fi
}
agent() { : >"$FAKE_LOG"; "$root/scripts/update-agent.sh" "$@" >"$work/out" 2>&1; }

FAKE_POLL='{"pending":false}' agent
expect 'nothing pending does nothing' test "$(grep -c '^update' "$FAKE_LOG")" = 0
expect 'the token is read from a file' grep -q token-ok "$FAKE_LOG"

FAKE_POLL='{"pending":true,"version":"v0.6.0"}' agent --swarm
expect 'a pending request runs the update' grep -q '^update --swarm --yes' "$FAKE_LOG"
expect 'the start is reported' grep -q 'report {"status":"running"' "$FAKE_LOG"
expect 'success is reported' grep -q 'report {"status":"done","message":"Girdra 0.6.0 is running."}' "$FAKE_LOG"

FAKE_POLL='{"pending":true,"version":"v0.6.0"}' FAKE_UPDATE_FAIL=1 agent && status=0 || status=$?
expect 'a failed update exits with an error' test "$status" != 0
expect 'failure is reported with the reason' grep -q 'report {"status":"failed","message":".*health check failed \\"api\\"' "$FAKE_LOG"

(unset GIRDRA_AGENT_TOKEN; "$root/scripts/update-agent.sh" >"$work/out" 2>&1) && status=0 || status=$?
expect 'a missing token is refused' test "$status" != 0

[ "$failures" -eq 0 ] || { echo "$failures failure(s)"; exit 1; }
echo 'All update-agent tests passed.'
