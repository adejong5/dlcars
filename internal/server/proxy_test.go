package server

import (
	"net/http"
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
	srv.cfg.AdminKey = "correct horse battery staple"
	srv.cfg.TrustedProxies = []string{"10.0.0.2"}
	saved := signInDelay
	defer func() { signInDelay = saved }()
	signInDelay = 0
	forwarded := map[string]string{"X-Forwarded-For": "198.51.100.7", "X-Forwarded-Proto": "https"}

	// Through the proxy: sign-in is allowed, its cookie only over HTTPS.
	viaProxy := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, addr: "10.0.0.2:40000", hdr: forwarded}
	rr := viaProxy.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/_/consoles"}}, nil)
	if rr.Code != http.StatusSeeOther {
		t.Fatalf("sign-in through the proxy: %d", rr.Code)
	}
	if c := rr.Result().Cookies(); len(c) != 1 || !c[0].Secure || c[0].MaxAge != int(adminCookieAge.Seconds()) {
		t.Errorf("admin cookie through the proxy %+v", c)
	}
	mustContain(t, viaProxy.do("GET", "/_/consoles", nil, nil).Body.String(), "at the reverse proxy in front")

	// A console through it is waiting from the browser's address.
	console := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, addr: "10.0.0.2:40001", hdr: forwarded}
	console.do("GET", "/", nil, nil)
	if q := store.Requests(); len(q) != 1 || q[0].Addr != "198.51.100.7" {
		t.Errorf("waiting %+v", q)
	}

	// The same headers from elsewhere are the sender's say: plain HTTP,
	// from its own address.
	direct := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, addr: "192.168.1.9:40000", hdr: forwarded}
	if rr := direct.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/"}}, nil); rr.Code != http.StatusForbidden {
		t.Errorf("forged headers signed in: %d", rr.Code)
	}
	direct.do("GET", "/", nil, nil)
	addrs := map[string]bool{}
	for _, q := range store.Requests() {
		addrs[q.Addr] = true
	}
	if !addrs["192.168.1.9"] {
		t.Errorf("forged X-Forwarded-For taken: %v", addrs)
	}

	// A proxy that reached the browser over plain HTTP says so.
	plainProxy := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, addr: "10.0.0.2:40002",
		hdr: map[string]string{"X-Forwarded-For": "198.51.100.8", "X-Forwarded-Proto": "http"}}
	if rr := plainProxy.do("GET", "/_/login", nil, nil); rr.Code != http.StatusForbidden {
		t.Errorf("plain HTTP through the proxy: %d", rr.Code)
	}
}

// Over plain HTTP the admin signs in only from the server's own machine,
// unless ALLOW_PLAIN_ADMIN: the key isn't even checked, and a session
// cookie from before is refused.
func TestPlainSignInRefused(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	srv.cfg.AdminKey = "correct horse battery staple"
	saved := signInDelay
	defer func() { signInDelay = saved }()
	signInDelay = 0

	lan := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, addr: "192.168.1.9:40000"}
	rr := lan.do("GET", "/_/login", nil, nil)
	if rr.Code != http.StatusForbidden {
		t.Errorf("sign-in page over plain HTTP: %d", rr.Code)
	}
	mustContain(t, rr.Body.String(), "TLS_CERT", "TRUSTED_PROXIES", "ALLOW_PLAIN_ADMIN=true")
	if strings.Contains(rr.Body.String(), `type="password"`) {
		t.Error("the refusal asks for the key")
	}
	rr = lan.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/"}}, nil)
	if rr.Code != http.StatusForbidden || lan.cookies[adminCookie] != "" {
		t.Errorf("signed in over plain HTTP: %d %v", rr.Code, lan.cookies)
	}
	// A session from before doesn't hold over plain HTTP either.
	lan.cookies[adminCookie] = srv.adminToken(time.Now().Add(time.Hour))
	if rr := lan.do("GET", "/_/consoles", nil, nil); rr.Code != http.StatusSeeOther {
		t.Errorf("a session over plain HTTP: %d", rr.Code)
	}

	// From the server's own machine, the key never leaves it.
	for _, addr := range []string{"127.0.0.1:40000", "[::1]:40000"} {
		local := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, addr: addr}
		rr := local.do("GET", "/_/login", nil, nil)
		if rr.Code != http.StatusOK || strings.Contains(rr.Body.String(), "plain HTTP") {
			t.Errorf("%s: sign-in page %d", addr, rr.Code)
		}
		if rr := local.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/"}}, nil); rr.Code != http.StatusSeeOther {
			t.Errorf("%s: sign-in %d", addr, rr.Code)
		}
	}

	// ALLOW_PLAIN_ADMIN accepts the risk, and the page says what it is.
	srv.cfg.AllowPlainAdmin = true
	mustContain(t, lan.do("GET", "/_/login", nil, nil).Body.String(), "anyone on the network can read the admin key")
	if rr := lan.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/"}}, nil); rr.Code != http.StatusSeeOther {
		t.Errorf("ALLOW_PLAIN_ADMIN: sign-in %d", rr.Code)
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
		admin := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, tls: true}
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
		if rr := console.do("GET", "/ex/ops", nil, nil); rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "OPERATIONS") {
			t.Errorf("TLS %v: the console's page after the swap: %d", overTLS, rr.Code)
		}
		devs, _ := store2.Devices()
		for _, d := range devs {
			store2.Revoke(d.Hash)
		}
	}
}
