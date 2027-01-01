#!/bin/sh
# Turns on the update from the app: generates the agent token, writes the variables in .env and the file of
# the agent, and (with --systemd) installs and starts the service and timer. See docs/updates.md.
#   scripts/setup-updates.sh --url https://girdra.example [--swarm] [--systemd]
# Run it in the directory of compose.yaml (or of stack.yaml with --swarm). It can run again: the token that
# .env already holds is kept. It never prints the token, and it does not restart the API: deploy the stack
# (or run `docker compose up -d`) afterwards.
#   --url        public address of the API, which the agent calls (or GIRDRA_AGENT_URL)
#   --swarm      use the GIRDRA_ variables of swarm/.env and run the agent with --swarm
#   --systemd    as root: write /etc/girdra-agent.env and the units, then enable the timer
#   --env-file   file of the agent when not --systemd (default: agent.env here)
set -eu

fail() {
	echo "$1" >&2
	exit 1
}

swarm= systemd= url=${GIRDRA_AGENT_URL:-} agent_env=
while [ "$#" -gt 0 ]; do
	case "$1" in
	--swarm) swarm=1 ;;
	--systemd) systemd=1 ;;
	--url)
		[ "$#" -ge 2 ] || fail '--url needs an address.'
		url=$2
		shift
		;;
	--env-file)
		[ "$#" -ge 2 ] || fail '--env-file needs a path.'
		agent_env=$2
		shift
		;;
	*) fail 'Usage: scripts/setup-updates.sh --url ADDRESS [--swarm] [--systemd] [--env-file FILE]' ;;
	esac
	shift
done

[ -n "$url" ] || fail 'Give the address of the API with --url (https://girdra.example).'
case "$url" in http://* | https://*) ;; *) fail "$url is not an http(s) address." ;; esac
url=${url%/}

if [ -n "$swarm" ]; then
	file=stack.yaml
	prefix=GIRDRA_
else
	file=compose.yaml
	prefix=
fi
[ -f "$file" ] || fail "$file not found: run this script in the directory of the installation."

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
dir=$(pwd)
umask 077

# set_var FILE NAME VALUE: replaces the line NAME=..., or adds it.
set_var() {
	if [ -f "$1" ] && grep -q "^$2=" "$1"; then
		sed "s|^$2=.*|$2=$3|" "$1" >"$1.new"
		cat "$1.new" >"$1"
		rm -f "$1.new"
	else
		printf '%s=%s\n' "$2" "$3" >>"$1"
	fi
}

touch .env
chmod 600 .env

token=$(sed -n "s/^${prefix}UPDATES_AGENT_TOKEN=//p" .env | tail -n 1)
if [ -z "$token" ]; then
	command -v openssl >/dev/null 2>&1 || fail 'openssl is needed to generate the token.'
	token=$(openssl rand -hex 32)
fi

set_var .env "${prefix}UPDATES_ENABLED" true
set_var .env "${prefix}UPDATES_AGENT_TOKEN" "$token"
echo "Updated .env: ${prefix}UPDATES_ENABLED and ${prefix}UPDATES_AGENT_TOKEN."

if [ -n "$systemd" ]; then
	[ "$(id -u)" -eq 0 ] || fail '--systemd needs root: run it with sudo.'
	agent_env=/etc/girdra-agent.env
	units=${GIRDRA_SYSTEMD_DIR:-/etc/systemd/system}
elif [ -z "$agent_env" ]; then
	agent_env=$dir/agent.env
fi

: >"$agent_env"
chmod 600 "$agent_env"
set_var "$agent_env" GIRDRA_AGENT_URL "$url"
set_var "$agent_env" GIRDRA_AGENT_TOKEN "$token"
echo "Wrote $agent_env."

if [ -z "$systemd" ]; then
	echo "Run the agent from a timer: see docs/updates.md, or: set -a; . $agent_env; set +a; $here/update-agent.sh${swarm:+ --swarm}"
else
	cat >"$units/girdra-update-agent.service" <<UNIT
[Unit]
Description=Carry out the Girdra deployments requested from the app
Wants=network-online.target
After=network-online.target docker.service

[Service]
Type=oneshot
WorkingDirectory=$dir
EnvironmentFile=$agent_env
ExecStart=$here/update-agent.sh${swarm:+ --swarm}
TimeoutStartSec=30min
UNIT
	cat >"$units/girdra-update-agent.timer" <<'UNIT'
[Unit]
Description=Ask Girdra whether a deployment is requested

[Timer]
OnBootSec=2min
OnUnitActiveSec=1min

[Install]
WantedBy=timers.target
UNIT
	chmod 644 "$units/girdra-update-agent.service" "$units/girdra-update-agent.timer"
	if [ -z "${GIRDRA_SYSTEMD_DIR:-}" ]; then
		systemctl daemon-reload
		systemctl enable --now girdra-update-agent.timer
	fi
	echo "Installed and started girdra-update-agent.timer."
fi

if [ -n "$swarm" ]; then
	echo 'Next: redeploy the stack so that the API reads the flag (docker stack deploy, see docs/swarm.md).'
else
	echo 'Next: docker compose up -d, so that the API reads the flag.'
fi
