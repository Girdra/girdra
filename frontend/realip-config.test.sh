#!/bin/sh
# Checks the configuration generated from TRUSTED_PROXIES and ALLOW_INSECURE_HTTP.
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
output="$tmp/realip.conf"

# generate VARIABLE=VALUE...: runs the start-up script with only these variables.
generate() {
	rm -f "$output"
	env -i PATH="$PATH" GIRDRA_PROXY_CONF="$output" "$@" sh "$root/15-girdra-realip.sh" 2>"$tmp/log"
}
has() {
	grep -Fx -- "$1" "$output" >/dev/null || {
		echo "missing in the generated configuration: $1" >&2
		cat "$output" >&2
		exit 1
	}
}
has_not() {
	if grep -F -- "$1" "$output" >/dev/null; then
		echo "unexpected in the generated configuration: $1" >&2
		exit 1
	fi
}

for environment in production development; do
	generate APP_ENV=$environment TRUSTED_PROXIES='10.0.7.14, 172.30.80.0/24,fd00:5::1,fd00:80::/64'
	for entry in 10.0.7.14 172.30.80.0/24 fd00:5::1 fd00:80::/64; do
		has "set_real_ip_from $entry;"
		has "    $entry 1;"
	done
	has 'real_ip_header X-Forwarded-For;'
	has 'real_ip_recursive on;'
	test ! -s "$tmp/log"
done

# Optional: no proxy is trusted without it.
for unset in APP_ENV=production TRUSTED_PROXIES= 'TRAEFIK_TRUSTED_PROXY_CIDRS='; do
	generate "$unset"
	has '    default 0;'
	has '    default refuse;'
	has_not 'real_ip'
	has_not ' 1;'
done

# The former name still works, and gives way to the new one.
generate TRAEFIK_TRUSTED_PROXY_CIDRS='10.0.7.14/32,fd00:5::1/128'
has 'set_real_ip_from 10.0.7.14/32;'
has 'set_real_ip_from fd00:5::1/128;'
grep -q 'deprecated' "$tmp/log"
generate TRUSTED_PROXIES=10.0.7.15 TRAEFIK_TRUSTED_PROXY_CIDRS=10.0.7.14/32
has 'set_real_ip_from 10.0.7.15;'
has_not 10.0.7.14

for name in TRUSTED_PROXIES TRAEFIK_TRUSTED_PROXY_CIDRS; do
	for value in \
		'0.0.0.0/0' \
		'::/0' \
		'10.0.7.14/1' \
		'10.0.0.0/7' \
		'fc00::/6' \
		'10.0.7.14/33' \
		'fd00::/129' \
		'10.0.7.14/' \
		'10.0.7.14/08' \
		'10.0.7.14/2x' \
		'10.0.7.14/24/24' \
		'/24' \
		'999.0.0.1/32' \
		'10.0.7' \
		'1 0.0.0.1' \
		'2001:db8:::1/128' \
		'1::12345/128' \
		'gggg::1/128' \
		'traefik' \
		'*' \
		' ' \
		'10.0.7.14/32; return 403' \
		'10.0.7.14
10.0.7.15' \
		',' \
		'10.0.7.14/32,' \
		'10.0.7.14/32,,10.0.7.15/32'
	do
		if generate "$name=$value"; then
			echo "invalid trusted proxy unexpectedly accepted: $name=$value" >&2
			exit 1
		fi
		test ! -e "$output"
		test -s "$tmp/log"
	done
done

# Plain HTTP is refused unless asked otherwise, except in development.
generate APP_ENV=production ALLOW_INSECURE_HTTP=false
has '    default refuse;'
generate APP_ENV=production ALLOW_INSECURE_HTTP=true
has '    default allow;'
grep -q '^WARNING: ALLOW_INSECURE_HTTP' "$tmp/log"
generate APP_ENV=development
has '    default allow;'
if generate ALLOW_INSECURE_HTTP=yes; then
	echo 'invalid ALLOW_INSECURE_HTTP unexpectedly accepted' >&2
	exit 1
fi
echo 'Proxy configuration: OK'
