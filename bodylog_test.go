package httplib

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type logEntry struct{ request, response any }

type captureLogger struct {
	mu      sync.Mutex
	infos   []logEntry
	errorLs []logEntry
}

func (c *captureLogger) Info(_ context.Context, _ string, request, response any, _ time.Time) {
	c.mu.Lock()
	c.infos = append(c.infos, logEntry{request, response})
	c.mu.Unlock()
}

func (c *captureLogger) ErrorL(_ context.Context, _ string, request, response any, _ time.Time) {
	c.mu.Lock()
	c.errorLs = append(c.errorLs, logEntry{request, response})
	c.mu.Unlock()
}

// S-067: body logging may only truncate the log, never the request or response.
func TestBodyLog_RequestLargerThanLimitIsSentIntact(t *testing.T) {
	const payload = `{"amount":1234567}` // 18 bytes
	var got atomicString
	var gotLen atomicInt
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got.Store(string(b))
		gotLen.Store(r.ContentLength)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	lg := &captureLogger{}
	client := NewClient(WithMaxBodyLogBytes(4), WithLogger(lg), WithTimeout(2*time.Second))
	resp, err := client.Post(srv.URL, "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("request failed with body log on: %v", err)
	}
	_ = resp.Body.Close()

	if got.Load() != payload {
		t.Fatalf("server received %q, want the full %q", got.Load(), payload)
	}
	if gotLen.Load() != int64(len(payload)) {
		t.Fatalf("server saw Content-Length %d, want %d", gotLen.Load(), len(payload))
	}
	lg.mu.Lock()
	defer lg.mu.Unlock()
	if len(lg.infos) != 1 {
		t.Fatalf("expected one Info log, got %d (errors=%d)", len(lg.infos), len(lg.errorLs))
	}
	in := lg.infos[0].request.(map[string]any)
	if in["body_truncated"] != true {
		t.Fatalf("request log must flag truncation: %v", in)
	}
	if s, _ := in["body"].(string); strings.Contains(s, "1234567") {
		t.Fatalf("log must only hold the first 4 bytes: %q", s)
	}
}

func TestBodyLog_ResponseLargerThanLimitIsReturnedIntact(t *testing.T) {
	const payload = "0123456789abcdef" // 16 bytes
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, payload)
	}))
	defer srv.Close()

	lg := &captureLogger{}
	client := NewClient(WithMaxBodyLogBytes(4), WithLogger(lg), WithTimeout(2*time.Second))
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != payload {
		t.Fatalf("caller read %q, want the full %q", b, payload)
	}
	lg.mu.Lock()
	defer lg.mu.Unlock()
	out := lg.infos[0].response.(map[string]any)
	if out["body_truncated"] != true {
		t.Fatalf("response log must flag truncation: %v", out)
	}
}

func TestBodyLog_SmallBodiesAreNotFlaggedTruncated(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	lg := &captureLogger{}
	client := NewClient(WithMaxBodyLogBytes(100), WithLogger(lg), WithTimeout(2*time.Second))
	resp, err := client.Post(srv.URL, "text/plain", strings.NewReader("hi"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(b) != "hi" {
		t.Fatalf("echo = %q", b)
	}
	lg.mu.Lock()
	defer lg.mu.Unlock()
	if lg.infos[0].request.(map[string]any)["body_truncated"] != false {
		t.Fatalf("unexpected truncation flag: %v", lg.infos[0].request)
	}
}

func TestBodyLog_RequestBodyReadErrorIsLogged(t *testing.T) {
	lg := &captureLogger{}
	rt := newLogTransport(&spyRoundTripper{}, 8, lg)
	req, _ := http.NewRequest(http.MethodPost, "https://example.test/p", errReader{})
	if _, err := rt.RoundTrip(req); err == nil {
		t.Fatal("expected read error")
	}
	if len(lg.errorLs) != 1 {
		t.Fatalf("errors logged = %d", len(lg.errorLs))
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestBodyLog_ResponseBodyReadErrorIsLogged(t *testing.T) {
	lg := &captureLogger{}
	base := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(errReader{})}, nil
	})
	rt := newLogTransport(base, 8, lg)
	req, _ := http.NewRequest(http.MethodGet, "https://example.test/p", nil)
	if _, err := rt.RoundTrip(req); err == nil {
		t.Fatal("expected read error")
	}
	if len(lg.errorLs) != 1 {
		t.Fatalf("errors logged = %d", len(lg.errorLs))
	}
}

func TestBodyLog_NilResponseBody(t *testing.T) {
	lg := &captureLogger{}
	base := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}}, nil
	})
	rt := newLogTransport(base, 8, lg)
	req, _ := http.NewRequest(http.MethodGet, "https://example.test/p", nil)
	resp, err := rt.RoundTrip(req)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("resp=%v err=%v", resp, err)
	}
	if len(lg.infos) != 1 {
		t.Fatalf("infos = %d", len(lg.infos))
	}
}

func TestBodyLog_TransportErrorIsLoggedAndReturned(t *testing.T) {
	lg := &captureLogger{}
	base := roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, io.ErrClosedPipe })
	rt := newLogTransport(base, 8, lg)
	req, _ := http.NewRequest(http.MethodPost, "https://example.test/p", strings.NewReader("x"))
	if _, err := rt.RoundTrip(req); err != io.ErrClosedPipe {
		t.Fatalf("err = %v", err)
	}
	if len(lg.errorLs) != 1 {
		t.Fatalf("errors logged = %d", len(lg.errorLs))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type atomicString struct {
	mu sync.Mutex
	v  string
}

func (a *atomicString) Store(s string) { a.mu.Lock(); a.v = s; a.mu.Unlock() }
func (a *atomicString) Load() string   { a.mu.Lock(); defer a.mu.Unlock(); return a.v }

type atomicInt struct {
	mu sync.Mutex
	v  int64
}

func (a *atomicInt) Store(n int64) { a.mu.Lock(); a.v = n; a.mu.Unlock() }
func (a *atomicInt) Load() int64   { a.mu.Lock(); defer a.mu.Unlock(); return a.v }
