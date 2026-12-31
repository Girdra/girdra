#!/bin/sh
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
output="$tmp/trusted-proxies.conf"

APP_ENV=production \
	TRAEFIK_TRUSTED_PROXY_CIDRS='10.0.7.14/32,fd00:5::1/128' \
	TRAEFIK_TRUSTED_PROXY_INCLUDE="$output" \
	sh "$root/15-girdra-realip.sh"

grep -Fx 'set_real_ip_from 10.0.7.14/32;' "$output" >/dev/null
grep -Fx 'set_real_ip_from fd00:5::1/128;' "$output" >/dev/null
grep -Fx 'real_ip_header X-Forwarded-For;' "$output" >/dev/null
grep -Fx 'real_ip_recursive on;' "$output" >/dev/null

for cidr in \
	'10.0.7.0/24' \
	'10.0.7.14/1' \
	'0.0.0.0/0' \
	'999.0.0.1/32' \
	'2001:db8:::1/128' \
	'1::12345/128' \
	'gggg::1/128' \
	'10.0.7.14/32; return 403' \
	'10.0.7.14/32,,10.0.7.15/32'
do
	if APP_ENV=production \
		TRAEFIK_TRUSTED_PROXY_CIDRS="$cidr" \
		TRAEFIK_TRUSTED_PROXY_INCLUDE="$tmp/invalid.conf" \
		sh "$root/15-girdra-realip.sh" 2>/dev/null; then
		echo "invalid or broad trusted proxy CIDR unexpectedly passed: $cidr" >&2
		exit 1
	fi
done

if APP_ENV=production \
	TRAEFIK_TRUSTED_PROXY_INCLUDE="$tmp/missing.conf" \
	sh "$root/15-girdra-realip.sh" 2>/dev/null; then
	echo "missing trusted proxy CIDRs unexpectedly passed validation" >&2
	exit 1
fi

APP_ENV=development \
	TRAEFIK_TRUSTED_PROXY_INCLUDE="$tmp/development.conf" \
	sh "$root/15-girdra-realip.sh"
test ! -e "$tmp/development.conf"
