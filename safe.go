package httplib

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const defaultMaxRedirects = 3

// HostResolver resolves hostnames to IP addresses. Used by SafeTransport; nil uses net.DefaultResolver.
type HostResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
}

// SafeConfig configures SSRF protections for SafeTransport / NewSafeClient / WithSafeTransport.
type SafeConfig struct {
	// AllowedHosts is an optional hostname allowlist (exact match, case-insensitive).
	// Empty means any host is allowed subject to IP checks.
	AllowedHosts []string
	// MaxRedirects limits redirect hops (default 3 when <= 0).
	MaxRedirects int
	// Resolver overrides DNS resolution (tests). Nil uses net.DefaultResolver.
	Resolver HostResolver
	// AllowProxy keeps the base transport's proxy (by default HTTP_PROXY /
	// HTTPS_PROXY). A proxy resolves the target itself, so the dial-time IP check
	// then only sees the proxy address and no longer defends against DNS
	// rebinding. The proxy address must also pass that check.
	AllowProxy bool
}

type safeTransport struct {
	base   http.RoundTripper
	cfg    SafeConfig
	lookup func(ctx context.Context, host string) ([]net.IPAddr, error)
}

// NewSafeTransport wraps base with SSRF checks (host allowlist, blocked IP ranges after DNS).
// When base is nil, a clone of http.DefaultTransport is used. When base is *http.Transport,
// DialContext is wrapped so each dial re-validates resolved IPs (DNS rebinding defense)
// and its Proxy is cleared unless cfg.AllowProxy is set.
func NewSafeTransport(base http.RoundTripper, cfg SafeConfig) http.RoundTripper {
	cfg = normalizeSafeConfig(cfg)
	if base == nil {
		base = cloneDefaultTransport()
	}
	st := &safeTransport{
		base:   base,
		cfg:    cfg,
		lookup: lookupFrom(cfg.Resolver),
	}
	if ht, ok := base.(*http.Transport); ok {
		cloned := ht.Clone()
		if !cfg.AllowProxy {
			cloned.Proxy = nil
		}
		parent := cloned.DialContext
		if parent == nil {
			parent = (&net.Dialer{
				Timeout:   30 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext
		}
		cloned.DialContext = st.wrapDialContext(parent)
		st.base = cloned
	}
	return st
}

func normalizeSafeConfig(cfg SafeConfig) SafeConfig {
	if cfg.MaxRedirects <= 0 {
		cfg.MaxRedirects = defaultMaxRedirects
	}
	return cfg
}

func lookupFrom(r HostResolver) func(ctx context.Context, host string) ([]net.IPAddr, error) {
	if r != nil {
		return r.LookupIPAddr
	}
	return net.DefaultResolver.LookupIPAddr
}

func (t *safeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req == nil || req.URL == nil {
		return nil, fmt.Errorf("httplib: nil request URL")
	}
	if err := t.validateURL(req.Context(), req.URL); err != nil {
		return nil, err
	}
	return t.base.RoundTrip(req)
}

func (t *safeTransport) validateURL(ctx context.Context, u *url.URL) error {
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("httplib: empty host")
	}
	if len(t.cfg.AllowedHosts) > 0 && !hostAllowed(t.cfg.AllowedHosts, host) {
		return fmt.Errorf("httplib: host %q not in allowlist", host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return fmt.Errorf("httplib: blocked address %s", ip)
		}
		return nil
	}
	addrs, err := t.lookup(ctx, host)
	if err != nil {
		return fmt.Errorf("httplib: resolve %q: %w", host, err)
	}
	if len(addrs) == 0 {
		return fmt.Errorf("httplib: no addresses for host %q", host)
	}
	for _, a := range addrs {
		if isBlockedIP(a.IP) {
			return fmt.Errorf("httplib: blocked address %s for host %q", a.IP, host)
		}
	}
	return nil
}

func hostAllowed(allowlist []string, host string) bool {
	h := strings.ToLower(host)
	for _, a := range allowlist {
		if strings.ToLower(a) == h {
			return true
		}
	}
	return false
}

// isBlockedIP reports whether ip is unsuitable for outbound SSRF-safe dialing.
func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// "this network" 0.0.0.0/8 and limited broadcast
		if ip4[0] == 0 || ip4.Equal(net.IPv4bcast) {
			return true
		}
		// CGNAT / shared address space (RFC 6598)
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
	}
	return ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified()
}

func (t *safeTransport) wrapDialContext(parent func(ctx context.Context, network, addr string) (net.Conn, error)) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		var candidates []net.IP
		if ip := net.ParseIP(host); ip != nil {
			if isBlockedIP(ip) {
				return nil, fmt.Errorf("httplib: blocked address %s", ip)
			}
			candidates = []net.IP{ip}
		} else {
			addrs, lerr := t.lookup(ctx, host)
			if lerr != nil {
				return nil, fmt.Errorf("httplib: resolve %q: %w", host, lerr)
			}
			for _, a := range addrs {
				if isBlockedIP(a.IP) {
					continue
				}
				candidates = append(candidates, a.IP)
			}
			if len(candidates) == 0 {
				return nil, fmt.Errorf("httplib: no safe addresses for host %q", host)
			}
		}
		var last error
		for _, ip := range candidates {
			c, derr := parent(ctx, network, net.JoinHostPort(ip.String(), port))
			if derr == nil {
				return c, nil
			}
			last = derr
		}
		if last == nil {
			last = fmt.Errorf("httplib: dial %s failed", addr)
		}
		return nil, last
	}
}

func (t *safeTransport) checkRedirect(maxRedirects int) func(req *http.Request, via []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= maxRedirects {
			return fmt.Errorf("httplib: stopped after %d redirects", maxRedirects)
		}
		if req == nil || req.URL == nil {
			return fmt.Errorf("httplib: nil redirect URL")
		}
		return t.validateURL(req.Context(), req.URL)
	}
}

// asSafeTransport returns the underlying *safeTransport if rt is or wraps one.
func asSafeTransport(rt http.RoundTripper) *safeTransport {
	switch v := rt.(type) {
	case *safeTransport:
		return v
	case *transport:
		return asSafeTransport(v.base)
	default:
		return nil
	}
}
