package server

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

func get(t *testing.T, h http.Handler, path string, hdr map[string]string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET %s: %d", path, rr.Code)
	}
	return rr.Body.String()
}

func mustContain(t *testing.T, body string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("missing %q", w)
		}
	}
}

func TestCoreStandalone(t *testing.T) {
	srv := exampleServer(t)
	body := get(t, srv.Handler(), "/", nil)
	mustContain(t, body,
		`sse-connect="_/sse?watch=site&amp;boot=`+render.BootID()+`"`, // refreshes as the file changes
		"is loaded, 5 pages",
		// LCARS, here, is the home block; the other tabs are sidebar blocks.
		`<a class="home here" href="./">LCARS</a>`,
		`<a class="block block-3" href="_/consoles">03<span class="block-code">-Consoles</span>`,
		`href="_/pages">04<span class="block-code">-Pages</span>`,
		`href="_/components">05<span class="block-code">-Components</span>`,
		"fabricated data",
	)
	if strings.Contains(body, "no site file") || strings.Contains(body, "-Operations") {
		t.Error("a loaded site reported missing, or its pages in the tabs")
	}

	body = get(t, srv.Handler(), "/_/pages", nil)
	mustContain(t, body, `<a class="block block-4 here" href="_/pages">`, `<a class="home" href="./">LCARS</a>`, `<a href="ex/ops">Operations</a>`,
		"http://example.com/ex/thermal") // the address for a console

	srv.SetSiteError("ex", "site.yaml", errors.New("site.yaml:4: unknown setting \"titel\""))
	body = get(t, srv.Handler(), "/", nil)
	mustContain(t, body, "didn't load", `site.yaml:4: unknown setting &#34;titel&#34;`, "Its consoles keep showing the last version")
	mustContain(t, get(t, srv.Handler(), "/_/pages", nil), "the version before it")

	srv.SetSiteWarnings("ex", []string{"site.yaml:9: entity sensor.x is not in Home Assistant"})
	mustContain(t, get(t, srv.Handler(), "/", nil), "site.yaml:9: entity sensor.x is not in Home Assistant")
	mustContain(t, get(t, srv.Handler(), "/_/components", nil), `<a class="block block-5 here" href="_/components">`)
}

func TestCoreNoSite(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rnd, _ := render.New(false)
	srv := New(config.Config{Mock: true, SitePath: t.TempDir() + "/site.yaml"}, log, ha.NewMock(), rnd)
	mustContain(t, get(t, srv.Handler(), "/", nil), "There is no site file yet", "examples/site.yaml")
	mustContain(t, get(t, srv.Handler(), "/_/pages", nil), "There are no sites yet")
	srv = New(config.Config{Mock: true, SitePath: t.TempDir()}, log, ha.NewMock(), rnd)
	mustContain(t, get(t, srv.Handler(), "/", nil), "There are no site files yet", "<span class=\"core-code\">bridge.yaml</span>")
}

func TestCoreAddon(t *testing.T) {
	st, err := site.LoadFile("../../examples/site.yaml")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rnd, _ := render.New(false)
	srv := New(config.Config{Addon: true, SitePath: "/config/sites"}, log, ha.NewMock(), rnd)
	srv.SetSite("ex", "/config/sites/ex.yaml", st)
	info := ha.AddonInfo{Slug: "abcd1234_dlcars"}
	srv.SetAddonInfo(func(context.Context) (ha.AddonInfo, error) { return info, nil })
	ingress := map[string]string{"X-Ingress-Path": "/api/hassio_ingress/xyz", "X-Forwarded-Host": "homeassistant.local:8123"}

	// No console port yet: where to turn it on, and no addresses.
	body := get(t, srv.sidebarHandler(), "/", ingress)
	mustContain(t, body, "/addon_configs/abcd1234_dlcars/sites/ex.yaml", "/addon_configs/abcd1234_dlcars/sites</span>", "no console port yet")
	mustContain(t, get(t, srv.sidebarHandler(), "/_/consoles", ingress), "Turn on the console port", "Pairing is off")
	body = get(t, srv.sidebarHandler(), "/_/pages", ingress)
	mustContain(t, body, `<span class="core-code">/ex/ops</span>`, "Consoles can't open these yet")
	if strings.Contains(body, "http://homeassistant.local") {
		t.Error("console address shown without a console port")
	}

	info.ConsolePort = 8099
	mustContain(t, get(t, srv.sidebarHandler(), "/_/pages", ingress), "http://homeassistant.local:8099/ex/ops")
	mustContain(t, get(t, srv.sidebarHandler(), "/", ingress), "http://homeassistant.local:8099", "pairing off")

	// With pairing and HTTPS: the addresses use the certificate's name, and
	// the Consoles tab says whose it is and until when.
	srv.cfg.TLSCert, srv.cfg.TLSKey = "cert.pem", "key.pem"
	cert := testCert(t, time.Now().Add(60*24*time.Hour), "kiosk.example.com")
	srv.SetCertificate(func() *x509.Certificate { return cert })
	store, err := devices.Open(t.TempDir() + "/devices.json")
	if err != nil {
		t.Fatal(err)
	}
	srv.SetDevices(store)
	mustContain(t, get(t, srv.sidebarHandler(), "/_/pages", ingress), "https://kiosk.example.com:8099/ex/ops")
	mustContain(t, get(t, srv.sidebarHandler(), "/", ingress), "0 paired")
	body = get(t, srv.sidebarHandler(), "/_/consoles", ingress)
	mustContain(t, body, "https://kiosk.example.com:8099/</span>", "certificate for <span class=\"core-code\">kiosk.example.com</span>",
		"from Example CA", "valid until", "Pair a console")
	if strings.Contains(body, "plain HTTP") {
		t.Error("warned of plain HTTP with HTTPS on")
	}
	cert = testCert(t, time.Now().Add(5*24*time.Hour), "kiosk.example.com")
	mustContain(t, get(t, srv.sidebarHandler(), "/_/consoles", ingress), `<span class="font-gold">expires`)
}

// The app's consoles' port, without pairing, shows a console the status
// and the pages, never the admin side.
func TestCoreAddonConsolePort(t *testing.T) {
	srv := exampleServer(t)
	srv.cfg.Addon = true
	srv.cfg.AllowedHosts = []string{"example.com"} // httptest's host
	h := srv.ConsoleHandler()
	body := get(t, h, "/", nil)
	mustContain(t, body, "• Status", "Home Assistant", `<a class="home here" href="_/status">LCARS</a>`, `href="_/pages">03<span class="block-code">-Pages</span>`)
	for _, no := range []string{"CONSOLES", "examples/site.yaml", "Editing"} {
		if strings.Contains(body, no) {
			t.Errorf("a console's status shows %q", no)
		}
	}
	mustContain(t, get(t, h, "/_/pages", nil), `<a href="ex/ops">Operations</a>`, "http://example.com/ex/ops")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "/_/consoles", nil))
	if rr.Code != http.StatusNotFound {
		t.Errorf("consoles page on the consoles' port: %d", rr.Code)
	}
}

func TestConsoleBase(t *testing.T) {
	srv := exampleServer(t)
	cert := testCert(t, time.Now().Add(time.Hour), "*.example.net", "kiosk.example.com")
	for _, c := range []struct {
		host string
		tls  bool
		cert bool
		want string
	}{
		{"example.com", false, false, "http://example.com"},
		{"example.com:80", false, false, "http://example.com"},
		{"192.168.1.100:8080", false, false, "http://192.168.1.100:8080"},
		{"192.168.1.100:8443", true, true, "https://kiosk.example.com:8443"}, // the certificate's name
		{"wall.example.net:443", true, true, "https://wall.example.net"},     // a name it covers
		{"[2001:db8::1]:8080", false, false, "http://[2001:db8::1]:8080"},
	} {
		req := httptest.NewRequest("GET", "/", nil)
		req.Host = c.host
		if c.tls {
			req.TLS = &tls.ConnectionState{}
		}
		srv.cert = nil
		if c.cert {
			srv.SetCertificate(func() *x509.Certificate { return cert })
		}
		if got := srv.consoleBase(req, ha.AddonInfo{}); got != c.want {
			t.Errorf("%s: %s, want %s", c.host, got, c.want)
		}
	}
}

// testCert is a self-signed certificate for names, from "Example CA".
func testCert(t *testing.T, notAfter time.Time, names ...string) *x509.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{Organization: []string{"Example CA"}, CommonName: names[0]},
		DNSNames:     names,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     notAfter,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// The Core's stream reloads on any site's problems and warnings too; a
// page's stream reloads only when its own site changes, and goes where its
// console is moved.
func TestReloadSubscriptions(t *testing.T) {
	srv := exampleServer(t)
	core, cancelCore := srv.subscribe(stream{})
	defer cancelCore()
	page, cancelPage := srv.subscribe(stream{site: "ex", console: "abc"})
	defer cancelPage()
	other, cancelOther := srv.subscribe(stream{site: "other"})
	defer cancelOther()
	got := func(ch <-chan string) string {
		select {
		case ev := <-ch:
			return ev
		default:
			return ""
		}
	}

	srv.SetSiteError("ex", "site.yaml", errors.New("x"))
	if got(core) != evReload {
		t.Fatal("Core not told of a new problem")
	}
	if got(page) != "" {
		t.Fatal("page reloaded for a problem; its site didn't change")
	}
	srv.RemoveSite("ex")
	if got(core) != evReload || got(page) != evReload {
		t.Fatal("not told the site changed")
	}
	if got(other) != "" {
		t.Fatal("another site's page reloaded")
	}
	srv.mu.Lock()
	srv.signalGoto("abc")
	srv.mu.Unlock()
	if got(page) != evGoto || got(core) != "" {
		t.Fatal("goto not only to its console's page")
	}
}

// The Core's Systems table says when Home Assistant's token is an
// administrator's, and why a user's is safer; mock data says neither.
func TestCoreShowsTokenLevel(t *testing.T) {
	srv := exampleServer(t)
	if body := get(t, srv.Handler(), "/", nil); strings.Contains(body, "administrator's token") {
		t.Error("mock data shows a token level")
	}
	srv.cfg.Mock = false // the mock reports an administrator's token
	mustContain(t, get(t, srv.Handler(), "/", nil), "with an administrator's token", "a user's token is safer", "HA_TOKEN")
}
