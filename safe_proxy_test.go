package httplib

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"testing"
)

// A proxy would resolve the target itself, so the dial-time IP check (the DNS
// rebinding defence) would only ever see the proxy's address.
func TestRecheckSafeTransport_IgnoresProxyByDefault(t *testing.T) {
	proxyURL, err := url.Parse("http://proxy.example.com:8080")
	if err != nil {
		t.Fatal(err)
	}
	dial := func(allowProxy bool) string {
		var dialed string
		base := &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
			DialContext: func(_ context.Context, _, addr string) (net.Conn, error) {
				dialed = addr
				return nil, errors.New("stop")
			},
		}
		rt := NewSafeTransport(base, SafeConfig{
			AllowProxy: allowProxy,
			Resolver: staticResolver{
				"proxy.example.com":  {net.ParseIP("93.184.216.1")},
				"target.example.com": {net.ParseIP("93.184.216.34")},
			},
		})
		req, _ := http.NewRequest(http.MethodGet, "http://target.example.com/", nil)
		if resp, rerr := rt.RoundTrip(req); rerr == nil {
			_ = resp.Body.Close()
		}
		return dialed
	}
	if got := dial(false); got != "93.184.216.34:80" {
		t.Fatalf("default dialed %q, want the checked target address", got)
	}
	if got := dial(true); got != "93.184.216.1:8080" {
		t.Fatalf("AllowProxy dialed %q, want the proxy", got)
	}
}
