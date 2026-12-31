package setup

import (
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"girdra.dev/girdra/internal/domain"
)

// hostPattern accepts host names and IPv4 addresses. Browsers send
// international names in their ASCII form.
var hostPattern = regexp.MustCompile(`^[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?(\.[a-z0-9_]([a-z0-9_-]*[a-z0-9_])?)*$`)

// defaultPorts holds the accepted schemes and the port that browsers leave out.
var defaultPorts = map[string]string{"http": "80", "https": "443"}

// ParsePublicAddress returns the origin that browsers send for an address:
// lower case, without the default port.
func ParsePublicAddress(raw string, allowHTTP bool) (*url.URL, error) {
	parsed, err := url.Parse(strings.ToLower(strings.TrimSpace(raw)))
	if err != nil || defaultPorts[parsed.Scheme] == "" ||
		parsed.User != nil || strings.Trim(parsed.Path, "/") != "" || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, invalidAddress("enter a full public address without a path, such as https://girdra.example.com")
	}

	host, port := parsed.Hostname(), parsed.Port()
	if len(host) > 253 || !hostPattern.MatchString(host) {
		return nil, invalidAddress("the public address must contain a host name or an IPv4 address")
	}

	if number, portErr := strconv.ParseUint(port, 10, 16); port != "" && (portErr != nil || number == 0) {
		return nil, invalidAddress("the port of the public address is not valid")
	}

	if parsed.Scheme != "https" && !allowHTTP && !loopback(host) {
		return nil, invalidAddress(
			"the public address must use HTTPS, unless ALLOW_INSECURE_HTTP=true is set on the web and API containers",
		)
	}

	origin := &url.URL{Scheme: parsed.Scheme, Host: host}
	if port != "" && port != defaultPorts[parsed.Scheme] {
		origin.Host = net.JoinHostPort(host, port)
	}

	return origin, nil
}

func invalidAddress(message string) error { return fmt.Errorf("%w: %s", domain.ErrInvalid, message) }

// loopback names the hosts that browsers and the web container accept over HTTP.
func loopback(host string) bool {
	ip := net.ParseIP(host)

	return host == "localhost" || strings.HasSuffix(host, ".localhost") || ip != nil && ip.IsLoopback()
}
