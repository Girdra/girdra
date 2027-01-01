package portal

import (
	"context"
	"errors"
	"net"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"go.girdra.dev/girdra/internal/domain"
	"go.girdra.dev/girdra/internal/message"
)

const (
	maxHosts      = 20
	hostCacheTime = 15 * time.Second
)

var hostLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// Host is a domain name that serves the portal and nothing else.
type Host struct {
	Name      string
	CreatedAt time.Time
}

// HostRepository stores the hosts. A host belongs to one instance only.
type HostRepository interface {
	ListHosts(ctx context.Context, owner string) ([]Host, error)
	// ListAllHosts returns the names of every host, for the resolution of a request.
	ListAllHosts(ctx context.Context) ([]string, error)
	// AddHost stores a host; a name that already exists is domain.ErrConflict.
	AddHost(ctx context.Context, owner string, host Host) error
	RemoveHost(ctx context.Context, owner, name string) error
}

// NormalizeHost returns the canonical name of a host, or an error when the
// value is not a plain domain name: no scheme, port, path or address.
func NormalizeHost(value string) (string, error) {
	name := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), ".")
	if name == "" || len(name) > 253 || net.ParseIP(strings.Trim(name, "[]")) != nil {
		return "", message.PortalHostInvalid.As(domain.ErrInvalid)
	}

	labels := strings.Split(name, ".")
	if len(labels) < 2 {
		return "", message.PortalHostInvalid.As(domain.ErrInvalid)
	}

	for _, label := range labels {
		if !hostLabel.MatchString(label) {
			return "", message.PortalHostInvalid.As(domain.ErrInvalid)
		}
	}

	return name, nil
}

// hostFromRequest reads the host of a Host header, without its port.
func hostFromRequest(header string) (string, bool) {
	host := header
	if h, _, err := net.SplitHostPort(header); err == nil {
		host = h
	}

	name, err := NormalizeHost(host)

	return name, err == nil
}

type hostCache struct {
	mu      sync.Mutex
	names   map[string]bool
	expires time.Time
}

// Hosts returns the hosts of the portal.
func (s *Service) Hosts(ctx context.Context, owner string) ([]Host, error) {
	return s.hosts.ListHosts(ctx, owner)
}

// HostNames returns every registered host name, sorted, for the proxy that routes them.
func (s *Service) HostNames(ctx context.Context) ([]string, error) {
	names, err := s.hosts.ListAllHosts(ctx)
	if err != nil {
		return nil, err
	}

	slices.Sort(names)

	return names, nil
}

// AddHost registers a host, which must be unique on the instance.
func (s *Service) AddHost(ctx context.Context, owner, value string) (Host, error) {
	name, err := NormalizeHost(value)
	if err != nil {
		return Host{}, err
	}

	current, err := s.hosts.ListHosts(ctx, owner)
	if err != nil {
		return Host{}, err
	}

	if len(current) >= maxHosts {
		return Host{}, message.PortalSelectionTooLarge.As(domain.ErrInvalid)
	}

	host := Host{Name: name, CreatedAt: s.now().UTC()}
	if err = s.hosts.AddHost(ctx, owner, host); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			return Host{}, message.PortalHostTaken.As(domain.ErrConflict)
		}

		return Host{}, err
	}

	s.cache.invalidate()

	return host, nil
}

// RemoveHost unregisters a host.
func (s *Service) RemoveHost(ctx context.Context, owner, value string) error {
	name, err := NormalizeHost(value)
	if err != nil {
		return err
	}

	if err = s.hosts.RemoveHost(ctx, owner, name); err != nil {
		return err
	}

	s.cache.invalidate()

	return nil
}

func (c *hostCache) invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.expires = time.Time{}
}

// IsPortalHost tells whether a Host header names a registered host. Any error
// reads as "no": an unknown host must behave like the main application.
func (s *Service) IsPortalHost(ctx context.Context, header string) bool {
	name, ok := hostFromRequest(header)
	if !ok || s.hosts == nil {
		return false
	}

	s.cache.mu.Lock()
	defer s.cache.mu.Unlock()

	if s.now().After(s.cache.expires) {
		names, err := s.hosts.ListAllHosts(ctx)
		if err != nil {
			return s.cache.names[name]
		}

		s.cache.names = make(map[string]bool, len(names))
		for _, known := range names {
			s.cache.names[known] = true
		}

		s.cache.expires = s.now().Add(hostCacheTime)
	}

	return s.cache.names[name]
}
