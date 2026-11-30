package httplib

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestIsBlockedIP(t *testing.T) {
	cases := []struct {
		ip      string
		blocked bool
	}{
		{"10.0.0.1", true},
		{"172.16.5.1", true},
		{"172.31.255.255", true},
		{"172.32.0.1", false},
		{"192.168.1.1", true},
		{"127.0.0.1", true},
		{"169.254.169.254", true},
		{"100.64.0.1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"::1", true},
		{"fc00::1", true},
		{"fd12:3456:789a::1", true},
		{"fe80::1", true},
		{"2001:4860:4860::8888", false},
		{"0.0.0.0", true},
	}
	for _, tc := range cases {
		ip := net.ParseIP(tc.ip)
		if ip == nil {
			t.Fatalf("parse %q", tc.ip)
		}
		if got := isBlockedIP(ip); got != tc.blocked {
			t.Errorf("isBlockedIP(%s) = %v, want %v", tc.ip, got, tc.blocked)
		}
	}
}

func TestSafeTransport_PrivateIPBlocked(t *testing.T) {
	rt := NewSafeTransport(http.DefaultTransport, SafeConfig{})
	req, err := http.NewRequest(http.MethodGet, "http://127.0.0.1/", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = rt.RoundTrip(req)
	if err == nil {
		t.Fatal("expected error for loopback")
	}
	if !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("err = %v, want blocked", err)
	}

	req, _ = http.NewRequest(http.MethodGet, "http://10.1.2.3/x", nil)
	_, err = rt.RoundTrip(req)
	if err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("10/8 err = %v", err)
	}

	req, _ = http.NewRequest(http.MethodGet, "http://169.254.169.254/latest/meta-data/", nil)
	_, err = rt.RoundTrip(req)
	if err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("metadata err = %v", err)
	}
}

func TestSafeTransport_Allowlist(t *testing.T) {
	rt := NewSafeTransport(okRoundTripper{}, SafeConfig{
		AllowedHosts: []string{"api.example.com"},
		Resolver:     staticResolver{"api.example.com": {net.ParseIP("93.184.216.34")}},
	})

	req, _ := http.NewRequest(http.MethodGet, "http://evil.example.com/", nil)
	_, err := rt.RoundTrip(req)
	if err == nil || !strings.Contains(err.Error(), "allowlist") {
		t.Fatalf("want allowlist error, got %v", err)
	}

	req, _ = http.NewRequest(http.MethodGet, "http://api.example.com/", nil)
	resp, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatalf("allowed host: %v", err)
	}
	_ = resp.Body.Close()
}

func TestSafeTransport_RedirectToPrivateBlocked(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Redirect(w, r, "http://127.0.0.1/secret", http.StatusFound)
	}))
	defer srv.Close()

	base := cloneDefaultTransport()
	base.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}

	client := NewSafeClient(SafeConfig{
		Resolver:     staticResolver{"public.test": {net.ParseIP("93.184.216.34")}},
		MaxRedirects: 3,
	}, WithTransport(base), WithTimeout(time.Second), WithLogger(nopLogger{}))

	req, err := http.NewRequest(http.MethodGet, "http://public.test/start", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected redirect to private to fail")
	}
	if !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("err = %v, want blocked", err)
	}
	if hits < 1 {
		t.Fatal("expected initial request to hit public server")
	}
}

func TestSafeTransport_PublicHostAllowed(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "public-ok")
	}))
	defer srv.Close()

	base := cloneDefaultTransport()
	base.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}

	client := NewSafeClient(SafeConfig{
		AllowedHosts: []string{"cdn.example"},
		Resolver:     staticResolver{"cdn.example": {net.ParseIP("1.1.1.1")}},
	}, WithTransport(base), WithTimeout(time.Second), WithLogger(nopLogger{}))

	req, err := http.NewRequest(http.MethodGet, "http://cdn.example/resource", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Do = %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(body) != "public-ok" {
		t.Fatalf("status=%d body=%q", resp.StatusCode, body)
	}
}

func TestSafeTransport_MaxRedirects(t *testing.T) {
	var n int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		http.Redirect(w, r, "http://cdn.example/hop", http.StatusFound)
	}))
	defer srv.Close()

	base := cloneDefaultTransport()
	base.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, srv.Listener.Addr().String())
	}

	client := NewSafeClient(SafeConfig{
		AllowedHosts: []string{"cdn.example"},
		Resolver:     staticResolver{"cdn.example": {net.ParseIP("1.1.1.1")}},
		MaxRedirects: 2,
	}, WithTransport(base), WithTimeout(time.Second), WithLogger(nopLogger{}))

	req, _ := http.NewRequest(http.MethodGet, "http://cdn.example/start", nil)
	resp, err := client.Do(req)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("expected max redirects error")
	}
	if !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("err = %v", err)
	}
}

func TestNewClient_ClonesDefaultTransport(t *testing.T) {
	c1 := NewClient()
	c2 := NewClient()
	lt1, ok := c1.Transport.(*transport)
	if !ok {
		t.Fatalf("type %T", c1.Transport)
	}
	lt2, ok := c2.Transport.(*transport)
	if !ok {
		t.Fatalf("type %T", c2.Transport)
	}
	if lt1.base == http.DefaultTransport {
		t.Fatal("client shares http.DefaultTransport pointer")
	}
	if lt1.base == lt2.base {
		t.Fatal("clients share the same cloned transport pointer")
	}
}

func TestWithLogger_Injected(t *testing.T) {
	spy := &spyLogger{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	client := NewClient(WithTimeout(time.Second), WithLogger(spy))
	req, _ := http.NewRequest(http.MethodGet, srv.URL, nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if spy.infos == 0 {
		t.Fatal("expected injected logger Info call")
	}
}

type okRoundTripper struct{}

func (okRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader("ok")),
	}, nil
}

type staticResolver map[string][]net.IP

func (r staticResolver) LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error) {
	ips, ok := r[host]
	if !ok {
		return nil, errors.New("not found: " + host)
	}
	out := make([]net.IPAddr, len(ips))
	for i, ip := range ips {
		out[i] = net.IPAddr{IP: ip}
	}
	return out, nil
}

type nopLogger struct{}

func (nopLogger) Info(context.Context, string, any, any, time.Time)   {}
func (nopLogger) ErrorL(context.Context, string, any, any, time.Time) {}

type spyLogger struct {
	mu    sync.Mutex
	infos int
}

func (s *spyLogger) Info(context.Context, string, any, any, time.Time) {
	s.mu.Lock()
	s.infos++
	s.mu.Unlock()
}

func (s *spyLogger) ErrorL(context.Context, string, any, any, time.Time) {}
