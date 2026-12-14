package httplib

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const defaultMaxRedirects = 3

var (
	// ErrBlockedAddress is returned when a request target is, or resolves to, a
	// loopback, private, link-local or otherwise reserved address. The message
	// names the host, never the resolved address, so internal topology does not
	// leak into logs or API responses.
	ErrBlockedAddress = errors.New("httplib: blocked address")
	// ErrHostNotAllowed is returned when SafeConfig.AllowedHosts does not list the host.
	ErrHostNotAllowed = errors.New("httplib: host not in allowlist")
	// ErrUnsafeScheme is returned for a URL scheme other than http and https, and
	// for a redirect from https to http.
	ErrUnsafeScheme = errors.New("httplib: unsafe URL scheme")
	// ErrTooManyRedirects is returned when a redirect chain exceeds SafeConfig.MaxRedirects.
	ErrTooManyRedirects = errors.New("httplib: too many redirects")
)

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
	// dialGuarded is true when every connection is opened through the wrapped
	// DialContext, which re-resolves and re-checks the target. validateURL then
	// skips its own DNS lookup: it would only repeat the dial-time check, once
	// per request instead of once per connection.
	dialGuarded bool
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
		// With a proxy the dial only sees the proxy address, so the target
		// must still be resolved and checked up front.
		st.dialGuarded = !cfg.AllowProxy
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
	if sc := strings.ToLower(u.Scheme); sc != "http" && sc != "https" {
		return fmt.Errorf("%w: %q", ErrUnsafeScheme, u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("httplib: empty host")
	}
	if len(t.cfg.AllowedHosts) > 0 && !hostAllowed(t.cfg.AllowedHosts, host) {
		return fmt.Errorf("%w: %q", ErrHostNotAllowed, host)
	}
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIP(ip) {
			return fmt.Errorf("%w: %q", ErrBlockedAddress, host)
		}
		return nil
	}
	if t.dialGuarded {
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
			return fmt.Errorf("%w: host %q resolves to a reserved address", ErrBlockedAddress, host)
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

// blockedPrefixes are ranges that net.IP's classifiers do not cover: reserved,
// documentation and benchmarking space, and IPv6 forms that embed an IPv4
// address (NAT64, 6to4, Teredo, IPv4-compatible) and so could reach an internal
// IPv4 host through a translator.
var blockedPrefixes = func() []netip.Prefix {
	var out []netip.Prefix
	for _, s := range []string{
		"192.0.0.0/24",    // IETF protocol assignments
		"192.0.2.0/24",    // TEST-NET-1
		"198.18.0.0/15",   // benchmarking
		"198.51.100.0/24", // TEST-NET-2
		"203.0.113.0/24",  // TEST-NET-3
		"240.0.0.0/4",     // reserved
		"::/96",           // IPv4-compatible (deprecated)
		"64:ff9b::/96",    // NAT64
		"64:ff9b:1::/48",  // local-use NAT64
		"100::/64",        // discard-only
		"2001::/32",       // Teredo
		"2001:db8::/32",   // documentation
		"2002::/16",       // 6to4
		"fec0::/10",       // site-local (deprecated)
		"192.88.99.0/24",  // 6to4 relay anycast (deprecated)
	} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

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
	if addr, ok := netip.AddrFromSlice(ip); ok {
		addr = addr.Unmap()
		for _, p := range blockedPrefixes {
			if p.Contains(addr) {
				return true
			}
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
				return nil, fmt.Errorf("%w: %q", ErrBlockedAddress, host)
			}
			candidates = []net.IP{ip}
		} else {
			addrs, lerr := t.lookup(ctx, host)
			if lerr != nil {
				return nil, fmt.Errorf("httplib: resolve %q: %w", host, lerr)
			}
			if len(addrs) == 0 {
				return nil, fmt.Errorf("httplib: no addresses for host %q", host)
			}
			// Reject the host when any answer is blocked, as validateURL does:
			// a name that also resolves to an internal address is hostile.
			for _, a := range addrs {
				if isBlockedIP(a.IP) {
					return nil, fmt.Errorf("%w: host %q resolves to a reserved address", ErrBlockedAddress, host)
				}
				candidates = append(candidates, a.IP)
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
			return fmt.Errorf("%w: stopped after %d", ErrTooManyRedirects, maxRedirects)
		}
		if req == nil || req.URL == nil {
			return fmt.Errorf("httplib: nil redirect URL")
		}
		if n := len(via); n > 0 && via[n-1].URL != nil &&
			strings.EqualFold(via[n-1].URL.Scheme, "https") && strings.EqualFold(req.URL.Scheme, "http") {
			return fmt.Errorf("%w: redirect from https to http", ErrUnsafeScheme)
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
