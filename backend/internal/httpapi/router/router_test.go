package router

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
)

func TestForwardedAddressIsOnlyTrustedFromProxies(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8")}
	for _, tc := range []struct {
		proxies              []netip.Prefix
		remote, header, want string
	}{
		{nil, "127.0.0.1:9", "198.51.100.7", "127.0.0.1"},
		{proxies, "127.0.0.1:9", "", "127.0.0.1"},
		{proxies, "127.0.0.1:9", "6.6.6.6, 198.51.100.7, 10.1.2.3", "198.51.100.7"},
		{proxies, "203.0.113.5:9", "198.51.100.7", "203.0.113.5"},
		{proxies, "127.0.0.1:9", "198.51.100.7, nonsense", "127.0.0.1"},
		{proxies, "[::ffff:127.0.0.1]:9", "2001:db8::1", "2001:db8::1"},
		{proxies, "127.0.0.1:9", "fe80::1%marked", "127.0.0.1"},
		{proxies, "127.0.0.1:9", "198.51.100.7, fe80::1%marked, 10.1.2.3", "10.1.2.3"},
		{proxies, "[fe80::1%eth0]:9", "", "fe80::1"},
	} {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		r.RemoteAddr = tc.remote
		r.Header.Set("X-Forwarded-For", tc.header)
		rt := &Router{Options: Options{TrustedProxies: tc.proxies}}
		if got := rt.clientIP(r).String(); got != tc.want {
			t.Errorf("%s forwarded for %q = %s, want %s", tc.remote, tc.header, got, tc.want)
		}
	}
}
