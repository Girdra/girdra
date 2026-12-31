#!/bin/sh
# Docker integration test: client address, public scheme, plain HTTP policy, live events and uploads,
# directly and behind each proxy example of docs/reverse-proxy.md. No host port is published.
# GIRDRA_WEB_IMAGE tests a built web image instead of the configuration files on a stock Nginx.
set -eu

dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
doc="$dir/../docs/reverse-proxy.md"
tmp=$(mktemp -d)
name="girdra-nginx-proxy-$$"
nginx_image=nginx:1.30.7-alpine
node_image=node:26-alpine
domain=girdra.example.com
containers="upstream client direct lan web caddy traefik nginx"

cleanup() {
	for container in $containers; do
		docker rm -fv "$name-$container" >/dev/null 2>&1 || true
	done
	docker network rm "$name-edge" "$name-proxy" >/dev/null 2>&1 || true
	rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM

fail() {
	echo "$1" >&2
	for container in $containers; do
		echo "-- $container" >&2
		docker logs --tail 15 "$name-$container" >&2 2>&1 || true
	done
	exit 1
}
expect() { # DESCRIPTION EXPECTED ACTUAL
	[ "$2" = "$3" ] || fail "$1: expected '$2', got '$3'"
}
address() { # CONTAINER NETWORK
	docker inspect --format "{{(index .NetworkSettings.Networks \"$name-$2\").IPAddress}}" "$name-$1"
}

# The client only reaches "edge". The web container behind the proxies only sits on "proxy".
docker network create "$name-edge" >/dev/null
docker network create "$name-proxy" >/dev/null
proxy_subnet=$(docker network inspect --format '{{(index .IPAM.Config 0).Subnet}}' "$name-proxy")

docker create --name "$name-upstream" --network "$name-proxy" --network-alias upstream \
	"$node_image" node /upstream.mjs >/dev/null
docker cp "$dir/tests/proxy-upstream.mjs" "$name-upstream:/upstream.mjs"
docker network connect --alias upstream "$name-edge" "$name-upstream"
docker create --name "$name-client" --network "$name-edge" --entrypoint sleep "$nginx_image" 600 >/dev/null

web() { # CONTAINER NETWORK ENVIRONMENT...
	container=$1 network=$2
	shift 2
	if [ -n "${GIRDRA_WEB_IMAGE:-}" ]; then
		docker create --name "$name-$container" --network "$name-$network" --network-alias "$container" \
			-e APP_ENV=production -e API_UPSTREAM=upstream "$@" "$GIRDRA_WEB_IMAGE" >/dev/null
		return
	fi
	docker create --name "$name-$container" --network "$name-$network" --network-alias "$container" \
		-e APP_ENV=production -e API_UPSTREAM=upstream -e 'NGINX_ENVSUBST_FILTER=^API_' \
		-e NGINX_ENVSUBST_TEMPLATE_DIR=/etc/nginx "$@" "$nginx_image" >/dev/null
	docker cp "$dir/nginx.conf.template" "$name-$container:/etc/nginx/default.conf.template"
	docker cp "$dir/15-girdra-realip.sh" "$name-$container:/docker-entrypoint.d/15-girdra-realip.sh"
	docker cp "$dir/25-validate-nginx.sh" "$name-$container:/docker-entrypoint.d/25-validate-nginx.sh"
}
web direct edge
web lan edge -e ALLOW_INSECURE_HTTP=true
web web proxy -e TRUSTED_PROXIES="$proxy_subnet"

# Each proxy runs the image and the files given by the documentation. Only the certificates differ:
# the test cannot obtain a public one.
example() { # PROXY FILE
	awk -v marker="<!-- test: $1 $2 -->" '
		$0 == marker { found = 1; next }
		found && /^```/ { if (inside) exit; inside = 1; next }
		inside { print }' "$doc" >"$tmp/example"
	[ -s "$tmp/example" ] || fail "no $1 example for $2 in docs/reverse-proxy.md"
}
install_example() { # PROXY FILE
	mkdir -p "$tmp/$1$(dirname "$2")"
	cp "$tmp/example" "$tmp/$1$2"
}
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=$domain" \
	-keyout "$tmp/privkey.pem" -out "$tmp/fullchain.pem" 2>/dev/null

example caddy /etc/caddy/Caddyfile
{ printf '{\n\tlocal_certs\n\tskip_install_trust\n}\n'; cat "$tmp/example"; } >"$tmp/caddyfile"
mv "$tmp/caddyfile" "$tmp/example"
install_example caddy /etc/caddy/Caddyfile

example traefik /etc/traefik/traefik.yml
sed '/^certificatesResolvers:/,$d' "$tmp/example" >"$tmp/static" && mv "$tmp/static" "$tmp/example"
install_example traefik /etc/traefik/traefik.yml
example traefik /etc/traefik/dynamic/girdra.yml
sed 's/certResolver: .*/{}/' "$tmp/example" >"$tmp/dynamic" && mv "$tmp/dynamic" "$tmp/example"
install_example traefik /etc/traefik/dynamic/girdra.yml

example nginx /etc/nginx/conf.d/girdra.conf
install_example nginx /etc/nginx/conf.d/girdra.conf
mkdir -p "$tmp/nginx/etc/nginx/certs"
mv "$tmp/privkey.pem" "$tmp/fullchain.pem" "$tmp/nginx/etc/nginx/certs/"

for proxy in caddy traefik nginx; do
	image=$(grep -o "^Image \`$proxy:[^\`]*" "$doc" | cut -d'`' -f2)
	docker create --name "$name-$proxy" --network "$name-edge" --network-alias "$proxy" "$image" >/dev/null
	docker network connect "$name-proxy" "$name-$proxy"
	docker cp "$tmp/$proxy/etc" "$name-$proxy:/"
done

docker start "$name-upstream" "$name-client" "$name-direct" "$name-lan" "$name-web" >/dev/null
docker start "$name-caddy" "$name-traefik" "$name-nginx" >/dev/null
client_ip=$(address client edge)

client() { docker exec "$name-client" curl -4 -sk --max-time 20 "$@"; }
wait_for() { # DESCRIPTION CURL_ARGUMENTS...
	description=$1
	shift
	attempts=0
	until client -f -o /dev/null "$@"; do
		attempts=$((attempts + 1))
		[ "$attempts" -lt 60 ] || fail "$description does not answer"
		sleep 0.5
	done
}
# Every header a client could use to pretend to be someone else or to be on HTTPS.
forged() {
	client -H 'X-Forwarded-For: 203.0.113.9' -H 'X-Real-IP: 203.0.113.9' -H 'X-Forwarded-Proto: https' \
		-H 'X-Forwarded-Host: evil.example' -H 'Forwarded: for=203.0.113.9;proto=https' "$@"
}
status() { client -o /dev/null -w '%{http_code}' "$@"; }

# Without TRUSTED_PROXIES, no header is trusted and plain HTTP is limited to localhost.
wait_for 'the direct web container' http://direct:8080/api/health
for path in /api/v1/items /.well-known/openid-configuration /oauth/token /mcp /api/calendar/token.ics; do
	expect "forged headers on $path" "$client_ip $client_ip http localhost:8080 - - 0" \
		"$(forged --connect-to localhost:8080:direct:8080 "http://localhost:8080$path")"
done
for path in / /api/v1/items /mcp; do
	expect "plain HTTP on $path" 403 "$(status "http://direct:8080$path")"
	expect "forged HTTPS on $path" 403 "$(status -H 'X-Forwarded-Proto: https' "http://direct:8080$path")"
done
expect 'plain HTTP write' 403 "$(status -d '{}' http://direct:8080/api/v1/items)"
client http://direct:8080/ | grep -q 'set TRUSTED_PROXIES' || fail 'the refusal does not explain what to do'
expect 'health probe over plain HTTP' ok "$(client http://direct:8080/healthz)"

# Plain HTTP on request, with a warning.
wait_for 'the plain HTTP web container' http://lan:8080/api/health
expect 'allowed plain HTTP' "$client_ip $client_ip http lan:8080 - - 0" "$(forged http://lan:8080/api/v1/items)"
docker logs "$name-lan" 2>&1 | grep -q 'WARNING: ALLOW_INSECURE_HTTP' || fail 'no plain HTTP warning'

# A trusted peer decides the scheme, with one clear value.
wait_for 'the nginx example' --connect-to "$domain:443:nginx:443" "https://$domain/api/health"
peer() { docker exec "$name-nginx" curl -s -o /dev/null -w '%{http_code}' -H "$1" http://web:8080/api/v1/items; }
expect 'HTTPS from a trusted peer' 200 "$(peer 'X-Forwarded-Proto: https')"
expect 'HTTP from a trusted peer' 403 "$(peer 'X-Forwarded-Proto: http')"
expect 'several schemes from a trusted peer' 403 "$(peer 'X-Forwarded-Proto: https, http')"
expect 'no scheme from a trusted peer' 403 "$(peer 'X-Other: https')"
docker exec "$name-web" mkdir -p /usr/share/nginx/html/directory
expect 'directory redirect' /directory/ "$(docker exec "$name-nginx" curl -s -o /dev/null \
	-w '%header{location}' -H 'X-Forwarded-Proto: https' http://web:8080/directory)"

docker exec "$name-client" sh -c 'head -c 26214400 /dev/zero >/tmp/upload'
for proxy in caddy traefik nginx; do
	through() { "$@" --connect-to "$domain:443:$proxy:443" --connect-to "$domain:80:$proxy:80"; }
	through wait_for "the $proxy example" "https://$domain/api/health"
	expect "$proxy: client address and scheme" "$client_ip $client_ip https $domain - - 0" \
		"$(through client "https://$domain/api/v1/items")"
	expect "$proxy: forged headers" "$client_ip $client_ip https $domain - - 0" \
		"$(through forged "https://$domain/api/v1/items")"
	case $(through status "http://$domain/") in
	301 | 308) ;;
	*) fail "$proxy: plain HTTP is not redirected" ;;
	esac
	expect "$proxy: 25 MiB upload" "$client_ip $client_ip https $domain - - 26214400" \
		"$(through client -H 'Expect:' --data-binary @/tmp/upload "https://$domain/api/v1/attachments")"
	# The stream never ends: the event must arrive while it is open.
	expect "$proxy: live events" 'data: live' \
		"$(through client -N --max-time 2 "https://$domain/api/v1/events" || true)"
done
echo 'Reverse proxies: OK'
