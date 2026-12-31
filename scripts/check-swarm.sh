#!/bin/sh
# Checks swarm/stack.yaml without a Swarm: the file renders, and the MongoDB scripts of swarm/ are the
# ones that compose.yaml carries, since Swarm cannot read configs written inline.
set -eu

cd "$(dirname -- "$0")/.."

extract() { # CONFIG: prints the content of a config of compose.yaml as a script
	awk -v name="  $1:" '
		$0 == name { found = 1; next }
		found && /^    content: \|$/ { body = 1; next }
		body && /^      / { sub(/^      /, ""); gsub(/\$\$/, "$"); print; next }
		body && /^$/ { print; next }
		body { exit }
	' compose.yaml
}

for pair in start-mongo:swarm/start-mongo.sh check-mongo:swarm/check-mongo.js; do
	config=${pair%%:*} file=${pair#*:}
	extract "$config" | diff - "$file" >/dev/null ||
		{ echo "$file differs from the config $config of compose.yaml." >&2; exit 1; }
done

GIRDRA_VERSION=0.0.0 GIRDRA_DOMAIN=girdra.example.com GIRDRA_TRUSTED_PROXIES=10.0.0.2/32 \
	docker stack config -c swarm/stack.yaml >/dev/null
echo 'Swarm stack: ok'
