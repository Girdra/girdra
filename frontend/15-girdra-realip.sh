#!/bin/sh
# Generates the proxy trust and the plain HTTP policy used by nginx.conf.template.
#
# TRUSTED_PROXIES      optional, comma-separated IP addresses and CIDR ranges. Without it, no
#                      proxy header is trusted.
# TRAEFIK_TRUSTED_PROXY_CIDRS  former name, read only when TRUSTED_PROXIES is empty.
# ALLOW_INSECURE_HTTP  "true" serves plain HTTP outside localhost.
set -eu

fail() {
	echo "$1" >&2
	exit 1
}

valid_ipv4_host() {
	printf '%s\n' "$1" | awk -F. '
		NF != 4 { exit 1 }
		{
			for (i = 1; i <= 4; i++) {
				if ($i !~ /^[0-9]+$/ || length($i) > 3 || $i + 0 > 255 ||
					(length($i) > 1 && $i ~ /^0/)) {
					exit 1
				}
			}
		}
	'
}

valid_ipv6_host() {
	printf '%s\n' "$1" | awk '
		function group_count(value, groups, count, i) {
			if (value == "") return 0
			count = split(value, groups, ":")
			for (i = 1; i <= count; i++) {
				if (length(groups[i]) < 1 || length(groups[i]) > 4 ||
					groups[i] ~ /[^[:xdigit:]]/) return -1
			}
			return count
		}
		{
			address = $0
			if (address !~ /:/ || address ~ /:::/) exit 1
			compression = index(address, "::")
			if (compression) {
				left = substr(address, 1, compression - 1)
				right = substr(address, compression + 2)
				if (index(right, "::")) exit 1
				left_count = group_count(left)
				right_count = group_count(right)
				if (left_count < 0 || right_count < 0 ||
					left_count + right_count >= 8) exit 1
			} else if (group_count(address) != 8) {
				exit 1
			}
		}
	'
}

# valid_prefix PREFIX MINIMUM MAXIMUM
valid_prefix() {
	case "$1" in
	"" | *[!0-9]* | 0* | ????*) return 1 ;;
	esac
	[ "$1" -ge "$2" ] && [ "$1" -le "$3" ]
}

trusted=${TRUSTED_PROXIES:-}
if [ -z "$trusted" ] && [ -n "${TRAEFIK_TRUSTED_PROXY_CIDRS:-}" ]; then
	trusted=$TRAEFIK_TRUSTED_PROXY_CIDRS
	echo "TRAEFIK_TRUSTED_PROXY_CIDRS is deprecated: rename it to TRUSTED_PROXIES." >&2
fi

case "$trusted" in
,* | *, | *,,*) fail "TRUSTED_PROXIES must be a comma-separated list without empty entries." ;;
esac

case "${ALLOW_INSECURE_HTTP:-}" in
"" | false) policy=refuse ;;
true)
	policy=allow
	echo "WARNING: ALLOW_INSECURE_HTTP=true serves plain HTTP: anyone on the network can read sessions and data. Passkeys, push notifications and offline mode need HTTPS." >&2
	;;
*) fail "ALLOW_INSECURE_HTTP must be true or false." ;;
esac
# Local development and tests use other host names over HTTP.
case "${APP_ENV:-}" in
development | test) policy=allow ;;
esac

output="${GIRDRA_PROXY_CONF:-/etc/nginx/conf.d/10-girdra-realip.conf}"
temporary="${output}.tmp"
mkdir -p "$(dirname "$output")"

entries=""
newline='
'
old_ifs=$IFS
IFS=','
set -f
set -- $trusted
IFS=$old_ifs

for entry in "$@"; do
	cidr=$(printf '%s' "$entry" | sed 's/^[[:blank:]]*//;s/[[:blank:]]*$//')
	case "$cidr" in
	"" | *[!0-9A-Fa-f:./]* | */*/*) fail "Invalid trusted proxy: $cidr" ;;
	esac

	address=${cidr%/*}
	case "$address" in
	*:*)
		valid_ipv6_host "$address" || fail "Invalid IPv6 trusted proxy: $cidr"
		minimum=7 maximum=128
		;;
	*)
		valid_ipv4_host "$address" || fail "Invalid IPv4 trusted proxy: $cidr"
		minimum=8 maximum=32
		;;
	esac
	case "$cidr" in
	*/*)
		valid_prefix "${cidr#*/}" "$minimum" "$maximum" ||
			fail "Trusted proxy range must be between /$minimum and /$maximum: $cidr"
		;;
	esac
	entries="$entries$cidr$newline"
done

{
	if [ -n "$entries" ]; then
		printf '%s' "$entries" | sed 's/.*/set_real_ip_from &;/'
		echo 'real_ip_header X-Forwarded-For;'
		echo 'real_ip_recursive on;'
	fi
	# The peer of the connection, before the real IP module replaces it.
	echo 'geo $realip_remote_addr $girdra_trusted_proxy {'
	echo '    default 0;'
	printf '%s' "$entries" | sed 's/.*/    & 1;/'
	echo '}'
	echo 'map "" $girdra_http_policy {'
	echo "    default $policy;"
	echo '}'
} >"$temporary"
mv "$temporary" "$output"
