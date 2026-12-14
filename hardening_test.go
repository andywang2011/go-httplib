package httplib

import (
	"crypto/tls"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadBodyBounds(t *testing.T) {
	if b, err := ReadBody(strings.NewReader("hello"), 5); err != nil || string(b) != "hello" {
		t.Fatalf("%q %v", b, err)
	}
	if _, err := ReadBody(strings.NewReader("hello!"), 5); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("err = %v", err)
	}
	if _, err := ReadBody(strings.NewReader("x"), 0); err == nil {
		t.Fatal("zero limit accepted")
	}
	// An endless body stops at the limit instead of exhausting memory.
	if _, err := ReadBody(endless{}, 1<<16); !errors.Is(err, ErrBodyTooLarge) {
		t.Fatalf("err = %v", err)
	}
}

type endless struct{}

func (endless) Read(p []byte) (int, error) { return len(p), nil }

var _ io.Reader = endless{}

func TestSafeClientRefusesNonHTTPSchemesAndHidesAddresses(t *testing.T) {
	c := NewSafeClient(SafeConfig{})
	for _, u := range []string{"file:///etc/passwd", "gopher://example.test/", "ftp://example.test/"} {
		if _, err := c.Get(u); err == nil {
			t.Fatalf("%s accepted", u)
		}
	}
	_, err := c.Get("http://10.1.2.3/")
	if !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("err = %v", err)
	}
	// The host the caller asked for is in the message; nothing is resolved or echoed beyond it.
	if strings.Contains(err.Error(), "10.1.2.3 ") {
		t.Fatalf("message: %v", err)
	}
	_, err = NewSafeClient(SafeConfig{AllowedHosts: []string{"a.example"}}).Get("http://b.example/")
	if !errors.Is(err, ErrHostNotAllowed) {
		t.Fatalf("err = %v", err)
	}
}

func TestSafeRedirectRefusesHTTPSDowngrade(t *testing.T) {
	st := &safeTransport{cfg: SafeConfig{AllowedHosts: []string{"a.example"}}, dialGuarded: true}
	check := st.checkRedirect(3)
	from, _ := http.NewRequest(http.MethodGet, "https://a.example/", nil)
	to, _ := http.NewRequest(http.MethodGet, "http://a.example/", nil)
	if err := check(to, []*http.Request{from}); !errors.Is(err, ErrUnsafeScheme) {
		t.Fatalf("err = %v", err)
	}
	if err := check(to, []*http.Request{from, from, from}); !errors.Is(err, ErrTooManyRedirects) {
		t.Fatalf("err = %v", err)
	}
}

func TestDefaultTransportHardening(t *testing.T) {
	tr := cloneDefaultTransport()
	if tr.TLSClientConfig == nil || tr.TLSClientConfig.MinVersion < tls.VersionTLS12 {
		t.Fatal("TLS 1.2 floor missing")
	}
	if tr.MaxIdleConnsPerHost < defaultMaxIdleConnsPerHost {
		t.Fatalf("MaxIdleConnsPerHost = %d", tr.MaxIdleConnsPerHost)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()
	if _, err := NewClient().Get(srv.URL); err != nil {
		t.Fatal(err)
	}
}
