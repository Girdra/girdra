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

# A second installation must not share a router, a service or an upstream with the first.
render() { GIRDRA_STACK=$1 GIRDRA_VERSION=0.0.0 GIRDRA_DOMAIN=girdra.example.com GIRDRA_TRUSTED_PROXIES=10.0.0.2/32 \
	docker stack config -c swarm/stack.yaml; }
first=$(render girdra) second=$(render girdra-prod)
has() { printf '%s\n' "$1" | grep -q -- "$2"; }
has "$first" 'API_UPSTREAM: girdra_api' || { echo 'The default stack must use girdra_api.' >&2; exit 1; }
has "$second" 'API_UPSTREAM: girdra-prod_api' && has "$second" 'routers.girdra-prod-web.rule' ||
	{ echo 'GIRDRA_STACK must rename the upstream and the Traefik routers.' >&2; exit 1; }
! has "$second" 'routers.girdra-web\.' && ! has "$second" 'API_UPSTREAM: girdra_api' ||
	{ echo 'GIRDRA_STACK leaves a fixed name in the stack.' >&2; exit 1; }
portal=$(GIRDRA_PORTAL_DOMAIN=community.example.org GIRDRA_STACK=girdra-prod GIRDRA_VERSION=0.0.0 GIRDRA_DOMAIN=girdra.example.com \
	GIRDRA_TRUSTED_PROXIES=10.0.0.2/32 docker stack config -c swarm/stack.yaml -c swarm/portal.yaml)
has "$portal" 'girdra-prod-portal.rule: Host(`community.example.org`)' && has "$portal" 'girdra-prod-portal.service: girdra-prod-web' ||
	{ echo 'swarm/portal.yaml must route GIRDRA_PORTAL_DOMAIN to the web service of the stack.' >&2; exit 1; }
echo 'Swarm stack: ok'
