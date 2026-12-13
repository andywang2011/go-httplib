package httplib

import (
	"net/http"
)

// Doer is implemented by http.Client for dependency injection and test doubles.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Client is an alias for http.Client that implements Doer.
type Client = http.Client

// NewClient returns an HTTP client with a logging RoundTripper; body logging is off by default.
func NewClient(options ...Option) *Client {
	s := &clientSettings{
		timeout:         defaultTimeout,
		transport:       defaultBaseTransport(),
		maxBodyLogBytes: 0,
	}
	for _, opt := range options {
		opt(s)
	}
	base := s.transport
	if base == nil {
		base = defaultBaseTransport()
	}
	var safeRT *safeTransport
	if s.safe != nil {
		base = NewSafeTransport(base, *s.safe)
		safeRT = asSafeTransport(base)
	}
	c := &Client{
		Timeout:   s.timeout,
		Transport: newLogTransport(base, s.maxBodyLogBytes, s.logger),
	}
	if safeRT != nil {
		c.CheckRedirect = safeRT.checkRedirect(safeRT.cfg.MaxRedirects)
	}
	return c
}

// NewSafeClient returns a client with SSRF protections (SafeTransport + redirect re-validation).
func NewSafeClient(cfg SafeConfig, options ...Option) *Client {
	opts := make([]Option, 0, len(options)+1)
	opts = append(opts, WithSafeTransport(cfg))
	opts = append(opts, options...)
	return NewClient(opts...)
}

// NewClientFromConfig builds a Client from cfg.
func NewClientFromConfig(cfg ClientConfig) *Client {
	opts := make([]Option, 0, 4)
	if cfg.Timeout > 0 {
		opts = append(opts, WithTimeout(cfg.Timeout))
	}
	if cfg.Transport != nil {
		opts = append(opts, WithRoundTripper(cfg.Transport))
	}
	if cfg.MaxBodyLogBytes > 0 {
		opts = append(opts, WithMaxBodyLogBytes(cfg.MaxBodyLogBytes))
	}
	if cfg.Logger != nil {
		opts = append(opts, WithLogger(cfg.Logger))
	}
	if cfg.Safe != nil {
		opts = append(opts, WithSafeTransport(*cfg.Safe))
	}
	return NewClient(opts...)
}
