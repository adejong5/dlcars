package server

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/devices"
)

func TestForwardedFor(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/24")}
	trusted := func(a netip.Addr) bool { return proxies[0].Contains(a) }
	for _, c := range []struct {
		values []string
		want   string
	}{
		{[]string{"198.51.100.7"}, "198.51.100.7"},
		// The browser may send its own header: only the proxy's last
		// entry counts.
		{[]string{"203.0.113.9, 198.51.100.7"}, "198.51.100.7"},
		{[]string{"203.0.113.9", "198.51.100.7, 10.0.0.3"}, "198.51.100.7"},
		{[]string{"[2001:db8::7]:4711"}, "2001:db8::7"},
		{[]string{"198.51.100.7:4711"}, "198.51.100.7"},
		{[]string{"10.0.0.3, 10.0.0.4"}, "10.0.0.3"}, // only proxies: the first
		{[]string{"unknown"}, ""},
		{nil, ""},
	} {
		a, ok := forwardedFor(c.values, trusted)
		if got := map[bool]string{true: a.String(), false: ""}[ok]; got != c.want {
			t.Errorf("%q: %q, want %q", c.values, got, c.want)
		}
	}
}

// A trusted proxy's request is the browser's: its address, and HTTPS when
// the proxy says so. Anyone else's headers are ignored.
func TestTrustedProxies(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	srv.cfg.TrustedProxies = []string{"10.0.0.2"}
	pairCookieOf := func(rr *httptest.ResponseRecorder) *http.Cookie {
		for _, c := range rr.Result().Cookies() {
			if c.Name == pairCookie {
				return c
			}
		}
		t.Fatal("no pairing cookie")
		return nil
	}
	ask := func(addr string, hdr map[string]string) *http.Cookie {
		x := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, addr: addr, hdr: hdr}
		return pairCookieOf(x.do("GET", "/", nil, nil))
	}
	waitingFrom := func() map[string]bool {
		addrs := map[string]bool{}
		for _, q := range store.Requests() {
			addrs[q.Addr] = true
		}
		return addrs
	}

	// Through the proxy: the browser's address, and its HTTPS.
	if c := ask("10.0.0.2:40000", map[string]string{"X-Forwarded-For": "198.51.100.7", "X-Forwarded-Proto": "https"}); !c.Secure {
		t.Error("the pairing cookie through an HTTPS proxy isn't Secure")
	}
	if !waitingFrom()["198.51.100.7"] {
		t.Errorf("waiting %v", waitingFrom())
	}
	// A proxy that reached the browser over plain HTTP says so.
	if c := ask("10.0.0.2:40001", map[string]string{"X-Forwarded-For": "198.51.100.8", "X-Forwarded-Proto": "http"}); c.Secure {
		t.Error("the pairing cookie through a plain-HTTP proxy is Secure")
	}
	// The same headers from elsewhere are the sender's say: plain HTTP,
	// from its own address.
	if c := ask("192.168.1.9:40000", map[string]string{"X-Forwarded-For": "198.51.100.9", "X-Forwarded-Proto": "https"}); c.Secure {
		t.Error("forged X-Forwarded-Proto taken")
	}
	if w := waitingFrom(); !w["192.168.1.9"] || w["198.51.100.9"] {
		t.Errorf("forged X-Forwarded-For taken: %v", w)
	}
}

// Over plain HTTP a console's token is swapped when its cookie is set
// again, and its cookie lasts a month; over HTTPS the token stays.
func TestConsoleTokenSwap(t *testing.T) {
	path := t.TempDir() + "/devices.json"
	for _, overTLS := range []bool{false, true} {
		srv := exampleServer(t)
		store, _ := devices.Open(path)
		srv.SetDevices(store)
		srv.cfg.AdminKey = "correct horse battery staple"
		admin := &exchange{t: t, h: srv.AdminHandler(), cookies: map[string]string{}, tls: true}
		admin.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/"}}, nil)
		console := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, tls: overTLS}
		code := codeRe.FindStringSubmatch(console.do("GET", "/", nil, nil).Body.String())[1]
		admin.do("POST", "/_/consoles/approve", url.Values{"code": {code}, "name": {"Hall"}, "site": {"ex"}}, map[string]string{"HX-Request": "true"})
		rr := console.do("GET", "/", nil, nil)
		var age int
		for _, c := range rr.Result().Cookies() {
			if c.Name == deviceCookie {
				age = c.MaxAge
			}
		}
		if want := map[bool]time.Duration{false: devicePlainAge, true: deviceCookieAge}[overTLS]; age != int(want.Seconds()) {
			t.Errorf("TLS %v: device cookie for %ds", overTLS, age)
		}
		first := console.cookies[deviceCookie]

		// The next day (here, a restart): the cookie is set again.
		store2, _ := devices.Open(path)
		srv = exampleServer(t)
		srv.SetDevices(store2)
		console.h = srv.ConsoleHandler()
		console.do("GET", "/ex/ops", nil, nil)
		second := console.cookies[deviceCookie]
		if swapped := second != first; swapped == overTLS {
			t.Errorf("TLS %v: token swapped %v", overTLS, swapped)
		}
		if rr := console.do("GET", "/ex/ops", nil, nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "-Operations") {
			t.Errorf("TLS %v: the console's page after the swap: %d", overTLS, rr.Code)
		}
		devs, _ := store2.Devices()
		for _, d := range devs {
			store2.Revoke(d.Hash)
		}
	}
}
