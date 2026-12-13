package httplib

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/andywang2011/go-logging/redact"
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

// Doer is implemented by http.Client for dependency injection and test doubles.
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Client is an alias for http.Client that implements Doer.
type Client = http.Client

// Option configures NewClient.
type Option func(*clientSettings)

type clientSettings struct {
	timeout         time.Duration
	transport       http.RoundTripper
	maxBodyLogBytes int // 0: metadata-only logs (no body read)
	logger          Logger
	safe            *SafeConfig
}

type transport struct {
	base            http.RoundTripper
	maxBodyLogBytes int
	logger          Logger
}

func (t *transport) RoundTrip(req *http.Request) (*http.Response, error) {
	begin := time.Now()
	log := resolveLogger(t.logger)

	if t.maxBodyLogBytes <= 0 {
		return t.roundTripMetadataOnly(req, log, begin)
	}
	return t.roundTripWithBodyLog(req, log, begin)
}

func (t *transport) roundTripMetadataOnly(req *http.Request, log Logger, begin time.Time) (*http.Response, error) {
	input := requestLogMeta(req)
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		log.ErrorL(req.Context(), "api log: "+logLabel(req), input, err, begin)
		return resp, err
	}
	out := map[string]any{
		"status":         resp.StatusCode,
		"content_length": resp.ContentLength,
		"body_log_bytes": 0,
		"body_log_trunc": false,
	}
	log.Info(req.Context(), "api log: "+logLabel(req), input, out, begin)
	return resp, nil
}

// peekBody reads at most n+1 bytes of body to build a log sample. It returns
// the sample (at most n bytes), whether the body is longer than n, and a
// ReadCloser that still yields the complete original stream (sample first, then
// the unread rest), so logging never changes what is sent or returned.
func peekBody(body io.ReadCloser, n int) (sample []byte, truncated bool, whole io.ReadCloser, err error) {
	head, err := io.ReadAll(io.LimitReader(body, int64(n)+1))
	if err != nil {
		_ = body.Close()
		return nil, false, nil, err
	}
	truncated = len(head) > n
	sample = head
	if truncated {
		sample = head[:n]
	}
	whole = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(head), body), body}
	return sample, truncated, whole, nil
}

func (t *transport) roundTripWithBodyLog(req *http.Request, log Logger, begin time.Time) (*http.Response, error) {
	limit := t.maxBodyLogBytes
	peekLimit := max(limit, maxRedactParseBytes)
	input := requestLogMeta(req)
	if req.Body != nil && req.Body != http.NoBody {
		sample, tooBig, whole, err := peekBody(req.Body, peekLimit)
		if err != nil {
			log.ErrorL(req.Context(), "api log: "+logLabel(req), input, err, begin)
			return nil, err
		}
		// Do not mutate the caller's request; ContentLength stays as declared.
		req = req.Clone(req.Context())
		req.Body = whole
		input["body"], input["body_truncated"] = redactLoggedBody(sample, tooBig, limit)
	} else {
		input["body"], _ = redactLoggedBody(nil, false, limit)
	}

	resp, err := t.base.RoundTrip(req)
	if err != nil {
		log.ErrorL(req.Context(), "api log: "+logLabel(req), input, err, begin)
		return resp, err
	}
	if resp != nil && resp.Body != nil {
		if isStreamingResponse(resp) {
			// Peeking would hold back the response until limit bytes arrive.
			log.Info(req.Context(), "api log: "+logLabel(req), input, map[string]any{
				"body":           "[stream omitted]",
				"body_truncated": true,
				"status":         resp.StatusCode,
			}, begin)
			return resp, nil
		}
		sample, tooBig, whole, rerr := peekBody(resp.Body, peekLimit)
		if rerr != nil {
			// A RoundTripper must not return both a response and an error;
			// peekBody has already closed the body.
			log.ErrorL(req.Context(), "api log: "+logLabel(req), input, rerr, begin)
			return nil, rerr
		}
		resp.Body = whole
		body, trunc := redactLoggedBody(sample, tooBig, limit)
		log.Info(req.Context(), "api log: "+logLabel(req), input, map[string]any{
			"body":           body,
			"body_truncated": trunc,
			"status":         resp.StatusCode,
		}, begin)
		return resp, nil
	}
	log.Info(req.Context(), "api log: "+logLabel(req), input, map[string]any{"status": resp.StatusCode}, begin)
	return resp, nil
}

// isStreamingResponse reports responses that must not be buffered for logging.
func isStreamingResponse(resp *http.Response) bool {
	return strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream")
}

func logLabel(req *http.Request) string {
	if req.URL == nil {
		return ""
	}
	return req.URL.Host + req.URL.Path
}

// requestLogMeta builds log metadata; sensitive query params and headers are always redacted.
func requestLogMeta(req *http.Request) map[string]any {
	if req.URL == nil {
		return map[string]any{"method": req.Method}
	}
	q := req.URL.Query()
	m := map[string]any{
		"method": req.Method,
		"host":   req.URL.Scheme + "://" + req.URL.Host,
		"path":   req.URL.Path,
		"query":  redact.SpreadMaps(redactQuery(q)),
		"header": redact.SpreadMaps(redactHeaders(req.Header)),
	}
	return m
}

// legacySensitiveQueryKeys are exact-name keys that predate the shared redactor
// and are too generic to be substring rules ("key"), plus the mini program
// login code.
var legacySensitiveQueryKeys = map[string]struct{}{"key": {}, "js_code": {}}

// redactQuery masks sensitive query values regardless of body logging mode.
// It uses the same rules as the body redactor (substring and whole-key lists in
// go-logging, including client_secret, api_key and code) plus legacySensitiveQueryKeys.
func redactQuery(q url.Values) url.Values {
	if q == nil {
		return nil
	}
	out := bodyRedactor.RedactQuery(q)
	for k := range out {
		if _, bad := legacySensitiveQueryKeys[strings.ToLower(k)]; bad {
			out[k] = []string{"***"}
		}
	}
	return out
}

// redactLoggedBody redacts the whole body first and only then truncates the
// result to limit bytes, so a body longer than the log limit is still parsed as
// JSON and its secrets masked. tooBig means the body exceeded the parse cap and
// sample is only its beginning; such bodies are not logged. The bool result
// reports whether the logged text is shorter than the body.
func redactLoggedBody(sample []byte, tooBig bool, limit int) (string, bool) {
	if tooBig {
		return fmt.Sprintf("[body larger than %d bytes omitted]", maxRedactParseBytes), true
	}
	out := bodyRedactor.RedactJSONBody(string(sample))
	if len(sample) <= limit && len(out) <= limit {
		return out, false
	}
	return truncateLog(out, limit), true
}

// truncateLog keeps at most limit bytes of s (cut on a rune boundary) and notes
// how much was dropped.
func truncateLog(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return fmt.Sprintf("%s***truncated{%d}***", s[:cut], len(s)-cut)
}

var bodyRedactor = redact.NewDefaultRedactor()

func redactHeaders(h http.Header) http.Header {
	if h == nil {
		return nil
	}
	redacted := bodyRedactor.RedactHeaders(h)
	out := make(http.Header, len(redacted))
	for k, v := range redacted {
		switch s := v.(type) {
		case string:
			out[k] = []string{s}
		case []string:
			out[k] = s
		default:
			out[k] = []string{fmt.Sprint(s)}
		}
	}
	return out
}

// cloneDefaultTransport returns an independent copy of http.DefaultTransport when possible.
func cloneDefaultTransport() *http.Transport {
	if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		return dt.Clone()
	}
	return &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
}

func defaultBaseTransport() http.RoundTripper {
	return cloneDefaultTransport()
}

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

// NewTransport wraps tsp with metadata-only outbound logging (no body buffering).
func NewTransport(tsp http.RoundTripper) http.RoundTripper {
	if tsp == nil {
		tsp = defaultBaseTransport()
	}
	return newLogTransport(tsp, 0, nil)
}

// NewDebugTransport wraps tsp with truncated request/response body logging (maxBodyBytes, or DefaultMaxBodyLogBytes when <=0).
// Bodies are buffered up to 64 KiB (or maxBodyBytes if larger) before being
// redacted, so the response is held back until that much has arrived or the body
// ends. text/event-stream responses are not buffered. Use for debugging only.
func NewDebugTransport(tsp http.RoundTripper, maxBodyBytes int) http.RoundTripper {
	if tsp == nil {
		tsp = defaultBaseTransport()
	}
	if maxBodyBytes <= 0 {
		maxBodyBytes = DefaultMaxBodyLogBytes
	}
	return newLogTransport(tsp, maxBodyBytes, nil)
}

func newLogTransport(tsp http.RoundTripper, maxBodyLogBytes int, logger Logger) http.RoundTripper {
	return &transport{base: tsp, maxBodyLogBytes: maxBodyLogBytes, logger: logger}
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
