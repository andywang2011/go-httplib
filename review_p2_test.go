package httplib

import (
	"net"
	"net/url"
	"testing"
)

// B14: the whole "this network" block and the broadcast address are not public.
func TestB14_BlocksThisNetworkAndBroadcast(t *testing.T) {
	for _, s := range []string{"0.0.0.1", "0.255.255.255", "255.255.255.255", "::ffff:0.0.0.1"} {
		if !isBlockedIP(net.ParseIP(s)) {
			t.Errorf("%s is not blocked", s)
		}
	}
	if isBlockedIP(net.ParseIP("93.184.216.34")) {
		t.Error("public address blocked")
	}
}

// B38: the mini program login code never reaches the log.
func TestB38_JsCodeRedacted(t *testing.T) {
	got := redactQuery(url.Values{"js_code": {"abc123"}, "appid": {"wx1"}})
	if got.Get("js_code") == "abc123" || got.Get("appid") != "wx1" {
		t.Fatalf("%v", got)
	}
}
