package listtransfer

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	"go.girdra.dev/girdra/internal/domain"
)

const fetchTimeout = 2 * time.Minute

// Fetcher downloads a list bundle from an address the operator allowed.
//
// The address is only a transport for the bundle: it must use HTTPS, name one
// of the allowed hosts, resolve to a public address, and answer directly. The
// bundle still goes through Decode, with its size limit.
type Fetcher struct {
	hosts  map[string]struct{}
	client *http.Client
}

// NewFetcher allows the given host names. Without any host, Fetch always fails.
func NewFetcher(hosts []string) *Fetcher {
	return newFetcher(hosts, publicOnly)
}

func newFetcher(hosts []string, control func(network, address string, _ syscall.RawConn) error) *Fetcher {
	allowed := make(map[string]struct{}, len(hosts))

	for _, host := range hosts {
		if host = strings.ToLower(strings.TrimSpace(host)); host != "" {
			allowed[host] = struct{}{}
		}
	}

	dialer := &net.Dialer{Timeout: 15 * time.Second, Control: control}

	return &Fetcher{
		hosts: allowed,
		client: &http.Client{
			Timeout:   fetchTimeout,
			Transport: &http.Transport{DialContext: dialer.DialContext, Proxy: nil},
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Enabled reports whether at least one host is allowed.
func (f *Fetcher) Enabled() bool { return f != nil && len(f.hosts) > 0 }

// Fetch downloads and validates the bundle. A non-empty sha256 must match the
// downloaded bytes before anything is decoded.
func (f *Fetcher) Fetch(ctx context.Context, rawURL, wantSHA256 string) (Bundle, error) {
	if !f.Enabled() {
		return Bundle{}, fmt.Errorf("%w: import by address is disabled: set IMPORT_URL_HOSTS", domain.ErrInvalid)
	}

	target, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil {
		return Bundle{}, fmt.Errorf("%w: the address must be an https URL", domain.ErrInvalid)
	}

	if _, ok := f.hosts[strings.ToLower(target.Hostname())]; !ok {
		return Bundle{}, fmt.Errorf("%w: host %s is not in IMPORT_URL_HOSTS", domain.ErrInvalid, target.Hostname())
	}

	return f.download(ctx, target, wantSHA256)
}

func (f *Fetcher) download(ctx context.Context, target *url.URL, wantSHA256 string) (Bundle, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return Bundle{}, fmt.Errorf("%w: invalid address", domain.ErrInvalid)
	}

	response, err := f.client.Do(request)
	if err != nil {
		return Bundle{}, fmt.Errorf("download failed: %w", unwrapURLError(err))
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusOK {
		return Bundle{}, fmt.Errorf("download failed: the server answered %d", response.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, MaxBundleBytes+1))
	if err != nil {
		return Bundle{}, fmt.Errorf("download failed: %w", err)
	}

	if len(data) > MaxBundleBytes {
		return Bundle{}, fmt.Errorf("%w: list bundle exceeds 16 MiB", domain.ErrInvalid)
	}

	if want := strings.ToLower(strings.TrimSpace(wantSHA256)); want != "" {
		sum := sha256.Sum256(data)
		if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(want)) != 1 {
			return Bundle{}, fmt.Errorf("%w: the downloaded bundle does not match sha256", domain.ErrInvalid)
		}
	}

	return Decode(strings.NewReader(string(data)))
}

// unwrapURLError drops the address from a transport error, which may hold a one-time token.
func unwrapURLError(err error) error {
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return urlErr.Err
	}

	return err
}

// publicOnly refuses connections to loopback, private, link-local and other
// non-public addresses, whatever the name resolved to.
func publicOnly(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}

	ip := net.ParseIP(host)
	if ip == nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() {
		return fmt.Errorf("address %s is not public", host)
	}

	return nil
}
