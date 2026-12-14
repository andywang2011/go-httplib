package httplib

import (
	"bytes"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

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

// cloneDefaultTransport returns an independent copy of http.DefaultTransport when possible.
func cloneDefaultTransport() *http.Transport {
	t := newDefaultTransport()
	if t.TLSClientConfig == nil {
		t.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	} else if t.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.TLSClientConfig.MinVersion = tls.VersionTLS12
	}
	// The stdlib default keeps 2 idle connections per host, which makes a service
	// that talks to a few APIs reconnect (and re-handshake) under load.
	if t.MaxIdleConnsPerHost < defaultMaxIdleConnsPerHost {
		t.MaxIdleConnsPerHost = defaultMaxIdleConnsPerHost
	}
	return t
}

const defaultMaxIdleConnsPerHost = 32

func newDefaultTransport() *http.Transport {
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

func newLogTransport(tsp http.RoundTripper, maxBodyLogBytes int, logger Logger) http.RoundTripper {
	return &transport{base: tsp, maxBodyLogBytes: maxBodyLogBytes, logger: logger}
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
