package setup

import (
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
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
		return nil, message.AddressIncomplete.As(domain.ErrInvalid)
	}

	host, port := parsed.Hostname(), parsed.Port()
	if len(host) > 253 || !hostPattern.MatchString(host) {
		return nil, message.AddressHostInvalid.As(domain.ErrInvalid)
	}

	if number, portErr := strconv.ParseUint(port, 10, 16); port != "" && (portErr != nil || number == 0) {
		return nil, message.AddressPortInvalid.As(domain.ErrInvalid)
	}

	if parsed.Scheme != "https" && !allowHTTP && !loopback(host) {
		return nil, message.AddressHTTPSRequired.As(domain.ErrInvalid)
	}

	origin := &url.URL{Scheme: parsed.Scheme, Host: host}
	if port != "" && port != defaultPorts[parsed.Scheme] {
		origin.Host = net.JoinHostPort(host, port)
	}

	return origin, nil
}

// loopback names the hosts that browsers and the web container accept over HTTP.
func loopback(host string) bool {
	ip := net.ParseIP(host)

	return host == "localhost" || strings.HasSuffix(host, ".localhost") || ip != nil && ip.IsLoopback()
}
