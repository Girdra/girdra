#!/bin/sh
set -eu

if [ "${APP_ENV:-}" != "production" ]; then
	exit 0
fi

: "${TRAEFIK_TRUSTED_PROXY_CIDRS:?Set TRAEFIK_TRUSTED_PROXY_CIDRS to the exact Traefik edge-overlay CIDR(s).}"
case "$TRAEFIK_TRUSTED_PROXY_CIDRS" in
	,* | *, | *,,*)
		echo "Trusted proxy CIDRs must be a non-empty comma-separated list." >&2
		exit 1
		;;
esac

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

output="${TRAEFIK_TRUSTED_PROXY_INCLUDE:-/etc/nginx/conf.d/10-girdra-realip.conf}"
temporary="${output}.tmp"
mkdir -p "$(dirname "$output")"
: >"$temporary"

old_ifs=$IFS
IFS=','
set -f
set -- $TRAEFIK_TRUSTED_PROXY_CIDRS
IFS=$old_ifs

if [ "$#" -eq 0 ]; then
	echo "TRAEFIK_TRUSTED_PROXY_CIDRS must contain at least one CIDR." >&2
	exit 1
fi

for cidr in "$@"; do
	cidr=$(printf '%s' "$cidr" | tr -d '[:space:]')
	case "$cidr" in
	"" | *[!0-9A-Fa-f:./]* | *//* | */*/*)
		echo "Invalid trusted proxy host CIDR: $cidr" >&2
		exit 1
		;;
	*/32)
		address=${cidr%/32}
		if ! valid_ipv4_host "$address"; then
			echo "Invalid IPv4 trusted proxy host: $cidr" >&2
			exit 1
		fi
		printf 'set_real_ip_from %s;\n' "$cidr" >>"$temporary"
		;;
	*/128)
		address=${cidr%/128}
		if ! valid_ipv6_host "$address"; then
			echo "Invalid IPv6 trusted proxy host: $cidr" >&2
			exit 1
		fi
		printf 'set_real_ip_from %s;\n' "$cidr" >>"$temporary"
		;;
	*)
		echo "Trusted proxy entries must be CIDRs: $cidr" >&2
		exit 1
		;;
	esac
done

cat >>"$temporary" <<'EOF'
real_ip_header X-Forwarded-For;
real_ip_recursive on;
EOF
mv "$temporary" "$output"
