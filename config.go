package httplib

import (
	"net/http"
	"time"
)

const (
	// DefaultMaxBodyLogBytes is the default body truncation limit when body logging is enabled.
	DefaultMaxBodyLogBytes = 2000
	defaultTimeout         = 3 * time.Second

	// maxRedactParseBytes bounds how much of a body is buffered so it can be
	// parsed and redacted as a whole before the log line is truncated. Bodies
	// larger than this are not logged (only their absence is noted).
	maxRedactParseBytes = 64 << 10
)

// Option configures NewClient.
type Option func(*clientSettings)

type clientSettings struct {
	timeout         time.Duration
	transport       http.RoundTripper
	maxBodyLogBytes int // 0: metadata-only logs (no body read)
	logger          Logger
	safe            *SafeConfig
}

// ClientConfig is a structured alternative to functional options for NewClientFromConfig.
type ClientConfig struct {
	// Timeout is the client request timeout (default 3s when zero).
	Timeout time.Duration
	// Transport is the base RoundTripper (cloned DefaultTransport when nil).
	Transport http.RoundTripper
	// MaxBodyLogBytes is 0 for metadata-only logs; >0 enables truncated body logging.
	MaxBodyLogBytes int
	// Logger overrides the default go-logging.FromContext adapter when set.
	Logger Logger
	// Safe enables SSRF protections when non-nil.
	Safe *SafeConfig
}

// WithTimeout sets the client request timeout.
func WithTimeout(timeout time.Duration) Option {
	return func(s *clientSettings) {
		if timeout > 0 {
			s.timeout = timeout
		}
	}
}

// WithTransport sets the base RoundTripper wrapped by the logging transport.
func WithTransport(t *http.Transport) Option {
	return func(s *clientSettings) {
		if t != nil {
			s.transport = t
		}
	}
}

// WithRoundTripper sets any http.RoundTripper as the base wrapped by the
// logging transport. Unlike WithTransport it accepts custom transports (e.g. an
// OAuth2 or tracing round tripper). SafeTransport only guards dials when the
// base is an *http.Transport.
func WithRoundTripper(t http.RoundTripper) Option {
	return func(s *clientSettings) {
		if t != nil {
			s.transport = t
		}
	}
}

// WithMaxBodyLogBytes enables truncated body logging when n > 0; 0 keeps metadata-only logs.
func WithMaxBodyLogBytes(n int) Option {
	return func(s *clientSettings) {
		if n > 0 {
			s.maxBodyLogBytes = n
		}
	}
}

// WithLogger sets the Logger used by the logging RoundTripper.
func WithLogger(l Logger) Option {
	return func(s *clientSettings) {
		s.logger = l
	}
}

// WithSafeTransport wraps the base transport with SSRF protections and configures redirect limits.
func WithSafeTransport(cfg SafeConfig) Option {
	return func(s *clientSettings) {
		c := cfg
		s.safe = &c
	}
}
