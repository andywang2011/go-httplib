package httplib

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestIsBlockedIP_ReservedAndEmbeddedIPv4(t *testing.T) {
	for _, s := range []string{
		"192.0.0.192", "192.0.2.1", "198.18.0.1", "198.51.100.7", "203.0.113.9", "240.0.0.1",
		"64:ff9b::7f00:1", "64:ff9b::a00:1", "2002:7f00:1::1", "2001:0:4136:e378:8000:63bf:3fff:fdd2",
		"::7f00:1", "2001:db8::1", "::ffff:10.0.0.1", "100.100.100.200",
	} {
		if !isBlockedIP(net.ParseIP(s)) {
			t.Errorf("isBlockedIP(%s) = false, want true", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "2606:4700:4700::1111", "2001:4860:4860::8888"} {
		if isBlockedIP(net.ParseIP(s)) {
			t.Errorf("isBlockedIP(%s) = true, want false", s)
		}
	}
}

type countingResolver struct {
	calls atomic.Int32
	addrs []net.IPAddr
}

func (r *countingResolver) LookupIPAddr(context.Context, string) ([]net.IPAddr, error) {
	r.calls.Add(1)
	return r.addrs, nil
}

func dialTo(srv *httptest.Server) *http.Transport {
	base := cloneDefaultTransport()
	base.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}
	return base
}

// The dial guard already checks every connection, so the per-request
// pre-resolution must not add a second DNS lookup to each request.
func TestSafeClient_ResolvesOncePerConnectionNotPerRequest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "ok") }))
	defer srv.Close()
	res := &countingResolver{addrs: []net.IPAddr{{IP: net.ParseIP("1.1.1.1")}}}
	client := NewSafeClient(SafeConfig{Resolver: res}, WithTransport(dialTo(srv)), WithTimeout(time.Second), WithLogger(nopLogger{}))
	for i := 0; i < 3; i++ {
		resp, err := client.Get("http://svc.example/x")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}
	if got := res.calls.Load(); got != 1 {
		t.Fatalf("resolver called %d times for 3 keep-alive requests, want 1", got)
	}
}

// With a proxy the dial only sees the proxy, so the target is still pre-resolved.
func TestSafeClient_AllowProxyStillPreResolves(t *testing.T) {
	res := &countingResolver{addrs: []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}}
	client := NewSafeClient(SafeConfig{Resolver: res, AllowProxy: true}, WithTimeout(time.Second), WithLogger(nopLogger{}))
	if _, err := client.Get("http://internal.example/"); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("err = %v, want blocked", err)
	}
}

func TestSafeClient_MixedAnswersRejectedAtDial(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()
	res := &countingResolver{addrs: []net.IPAddr{{IP: net.ParseIP("8.8.8.8")}, {IP: net.ParseIP("127.0.0.1")}}}
	client := NewSafeClient(SafeConfig{Resolver: res}, WithTimeout(time.Second), WithLogger(nopLogger{}))
	if _, err := client.Get("http://rebind.example/"); err == nil || !errors.Is(err, ErrBlockedAddress) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("err = %v, want ErrBlockedAddress without the resolved address", err)
	}
}

func TestBodyLog_ResponseReadErrorReturnsNoResponse(t *testing.T) {
	base := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(errReader{})}, nil
	})
	rt := newLogTransport(base, 8, &captureLogger{})
	req, _ := http.NewRequest(http.MethodGet, "https://example.test/", nil)
	resp, err := rt.RoundTrip(req)
	if err == nil || resp != nil {
		t.Fatalf("resp=%v err=%v; RoundTrip must not return both", resp, err)
	}
}

// A JSON body longer than the log limit used to hit the "omitted" marker
// because the truncation broke the JSON before redaction.
func TestBodyLog_LargeJSONIsRedactedThenTruncated(t *testing.T) {
	payload := `{"password":"hunter2","zdata":"` + strings.Repeat("x", 500) + `"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = io.WriteString(w, payload)
	}))
	defer srv.Close()
	lg := &captureLogger{}
	client := NewClient(WithMaxBodyLogBytes(60), WithLogger(lg), WithTimeout(2*time.Second))
	resp, err := client.Post(srv.URL, "application/json", strings.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(got) != payload {
		t.Fatal("response must reach the caller intact")
	}
	lg.mu.Lock()
	defer lg.mu.Unlock()
	for _, e := range []any{lg.infos[0].request.(map[string]any)["body"], lg.infos[0].response.(map[string]any)["body"]} {
		s := e.(string)
		if strings.Contains(s, "hunter2") || !strings.Contains(s, "password") || !strings.Contains(s, "truncated{") || len(s) > 60+40 {
			t.Fatalf("body log = %q", s)
		}
	}
}

func TestBodyLog_BodyAboveParseCapIsNotLogged(t *testing.T) {
	big := strings.Repeat("a", maxRedactParseBytes+10)
	body, trunc := redactLoggedBody([]byte(big[:maxRedactParseBytes]), true, 100)
	if !trunc || strings.Contains(body, "aaaa") {
		t.Fatalf("body=%q trunc=%v", body, trunc)
	}
}

func TestTruncateLog_RuneBoundary(t *testing.T) {
	got := truncateLog("你好世界", 4) // 3 bytes per rune: cut must not split the second rune
	if !strings.HasPrefix(got, "你***") {
		t.Fatalf("got %q", got)
	}
}

func TestBodyLog_StreamingResponseIsNotBuffered(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-release
	}))
	defer srv.Close()
	defer close(release)
	lg := &captureLogger{}
	client := NewClient(WithMaxBodyLogBytes(1000), WithLogger(lg), WithTimeout(2*time.Second))
	start := time.Now()
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatalf("headers must arrive without waiting for the body: %v", err)
	}
	_ = resp.Body.Close()
	if time.Since(start) > time.Second {
		t.Fatal("response was held back")
	}
	lg.mu.Lock()
	defer lg.mu.Unlock()
	if lg.infos[0].response.(map[string]any)["body"] != "[stream omitted]" {
		t.Fatalf("log = %v", lg.infos[0].response)
	}
}

func TestWithRoundTripper_UsedAsBase(t *testing.T) {
	var hit atomic.Bool
	base := roundTripFunc(func(*http.Request) (*http.Response, error) {
		hit.Store(true)
		return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: http.NoBody}, nil
	})
	client := NewClient(WithRoundTripper(base), WithLogger(nopLogger{}))
	resp, err := client.Get("https://example.test/")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if !hit.Load() {
		t.Fatal("custom round tripper not used")
	}
}
