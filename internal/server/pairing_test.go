package server

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/site"
)

type exchange struct {
	t       *testing.T
	h       http.Handler
	cookies map[string]string
	tls     bool
	addr    string            // RemoteAddr; "" for httptest's
	hdr     map[string]string // sent with every request
}

func (x *exchange) do(method, path string, form url.Values, hdr map[string]string) *httptest.ResponseRecorder {
	x.t.Helper()
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	if x.tls {
		req.TLS = &tls.ConnectionState{}
	}
	if x.addr != "" {
		req.RemoteAddr = x.addr
	}
	for k, v := range x.hdr {
		req.Header.Set(k, v)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	for k, v := range x.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	rr := httptest.NewRecorder()
	x.h.ServeHTTP(rr, req)
	for _, c := range rr.Result().Cookies() {
		if c.MaxAge < 0 {
			delete(x.cookies, c.Name)
		} else {
			x.cookies[c.Name] = c.Value
		}
	}
	return rr
}

var codeRe = regexp.MustCompile(`<div class="pair-code">([A-Z0-9]+)</div>`)

// A console without a token sees only a code; approved on the admin page, it
// collects its token and sees the pages until it's revoked.
func TestPairing(t *testing.T) {
	srv := exampleServer(t)
	store, err := devices.Open(t.TempDir() + "/devices.json")
	if err != nil {
		t.Fatal(err)
	}
	srv.SetDevices(store)
	kiosk := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, tls: true}
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}

	rr := kiosk.do("GET", "/ex/ops", nil, nil)
	m := codeRe.FindStringSubmatch(rr.Body.String())
	if rr.Code != http.StatusOK || m == nil {
		t.Fatalf("pairing page: %d %s", rr.Code, rr.Body.String())
	}
	code := m[1]
	mustContain(t, rr.Body.String(), `<meta http-equiv="refresh" content="3">`, "PAIR THIS CONSOLE", `<button class="home">LCARS</button>`)
	if strings.Contains(rr.Body.String(), "OPERATIONS") || strings.Contains(rr.Body.String(), `href="ops"`) {
		t.Error("the pairing page shows the site's pages")
	}
	pc := rr.Result().Cookies()[0]
	if pc.Name != pairCookie || !pc.HttpOnly || pc.SameSite != http.SameSiteStrictMode || !pc.Secure {
		t.Errorf("pair cookie %+v", pc)
	}
	// Asking again keeps the code.
	if m := codeRe.FindStringSubmatch(kiosk.do("GET", "/ex/ops", nil, nil).Body.String()); m == nil || m[1] != code {
		t.Errorf("code changed: %v", m)
	}

	// Nothing else gets through; stylesheets and a bare health check do.
	for _, p := range []string{"/", "/ex/_/cells/ops-cell0", "/_/sse", "/_/components"} {
		rr := kiosk.do("GET", p, nil, map[string]string{"HX-Request": "true"})
		if rr.Code != http.StatusUnauthorized || rr.Header().Get("HX-Refresh") != "true" {
			t.Errorf("GET %s unpaired: %d", p, rr.Code)
		}
	}
	if rr := kiosk.do("POST", "/ex/_/action/bridge_lights", nil, map[string]string{"HX-Request": "true"}); rr.Code != http.StatusUnauthorized {
		t.Errorf("action unpaired: %d", rr.Code)
	}
	if rr := kiosk.do("GET", "/_/static/components.compat.css", nil, nil); rr.Code != http.StatusOK {
		t.Errorf("stylesheet: %d", rr.Code)
	}
	if body := kiosk.do("GET", "/healthz", nil, nil).Body.String(); strings.Contains(body, "site") {
		t.Errorf("health check tells an unpaired console about the site: %s", body)
	}
	// The admin page isn't on the consoles' port without ADMIN_KEY.
	if rr := kiosk.do("GET", "/_/consoles", nil, nil); rr.Code != http.StatusNotFound {
		t.Errorf("consoles page on the console port: %d", rr.Code)
	}

	// Approving needs htmx (other sites can't send the header) and a code
	// a console shows.
	if rr := admin.do("POST", "/_/consoles/approve", url.Values{"code": {code}, "name": {"Hall"}}, nil); rr.Code != http.StatusForbidden {
		t.Errorf("approve without htmx: %d", rr.Code)
	}
	hx := map[string]string{"HX-Request": "true"}
	mustContain(t, admin.do("POST", "/_/consoles/approve", url.Values{"code": {"ZZZZ"}, "name": {"Hall"}}, hx).Body.String(), "No console is showing that code")
	mustContain(t, admin.do("GET", "/_/consoles/waiting", nil, nil).Body.String(), code)
	mustContain(t, admin.do("POST", "/_/consoles/approve", url.Values{"code": {strings.ToLower(code)}, "name": {"Hall"}}, hx).Body.String(),
		"Hall is paired", "<td>Hall</td>")

	// The console's next request collects its token, once.
	rr = kiosk.do("GET", "/ex/ops", nil, nil)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/ex/ops" {
		t.Fatalf("collect: %d %s", rr.Code, rr.Header().Get("Location"))
	}
	var dc *http.Cookie
	for _, c := range rr.Result().Cookies() {
		if c.Name == deviceCookie {
			dc = c
		}
	}
	if dc == nil || !dc.HttpOnly || !dc.Secure || dc.SameSite != http.SameSiteStrictMode || dc.MaxAge < 300*24*3600 {
		t.Fatalf("device cookie %+v", dc)
	}
	if _, ok := kiosk.cookies[pairCookie]; ok {
		t.Error("pair cookie kept after pairing")
	}
	mustContain(t, kiosk.do("GET", "/ex/ops", nil, nil).Body.String(), "OPERATIONS", `sse-connect="_/sse"`)
	// / takes it to its page; its LCARS tab is its status, with its name.
	if rr := kiosk.do("GET", "/", nil, nil); rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/ex/ops" {
		t.Errorf("a paired console's /: %d %s", rr.Code, rr.Header().Get("Location"))
	}
	mustContain(t, kiosk.do("GET", "/_/status", nil, nil).Body.String(), "• STATUS", "Hall, paired", "ex, 4 pages", "HTTPS")
	if rr := kiosk.do("GET", "/ex/_/cells/ops-cell0", nil, hx); rr.Code == http.StatusUnauthorized {
		t.Error("a paired console's poll was refused")
	}
	// The stream refuses other sites' pages, even with the cookie.
	if rr := kiosk.do("GET", "/_/sse", nil, map[string]string{"Origin": "https://evil.example"}); rr.Code != http.StatusForbidden {
		t.Errorf("cross-site stream: %d", rr.Code)
	}
	if rr := kiosk.do("GET", "/_/sse", nil, map[string]string{"Sec-Fetch-Site": "cross-site"}); rr.Code != http.StatusForbidden {
		t.Errorf("cross-site stream: %d", rr.Code)
	}
	// So do actions (http.CrossOriginProtection).
	if rr := kiosk.do("POST", "/ex/_/action/bridge_lights", nil, map[string]string{"HX-Request": "true", "Sec-Fetch-Site": "cross-site"}); rr.Code != http.StatusForbidden {
		t.Errorf("cross-site action: %d", rr.Code)
	}
	// A console's page doesn't open the admin page.
	if rr := kiosk.do("GET", "/_/consoles", nil, nil); rr.Code != http.StatusNotFound {
		t.Errorf("consoles page for a console: %d", rr.Code)
	}

	// Revoked, it pairs again.
	devs, _ := store.Devices()
	mustContain(t, admin.do("POST", "/_/consoles/revoke", url.Values{"hash": {devs[0].Hash}}, hx).Body.String(), "Hall is unpaired", "No console is paired")
	if m := codeRe.FindStringSubmatch(kiosk.do("GET", "/ex/ops", nil, nil).Body.String()); m == nil {
		t.Error("a revoked console still sees the page")
	}
}

// ADMIN_KEY puts the admin page on the consoles' port, for whoever signs in
// with it; the session is a cookie that makes the Core theirs.
func TestAdminSignIn(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	srv.cfg.AdminKey = "correct horse battery staple"
	admin := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, tls: true}

	// Signed out: the admin page sends the browser to sign in, and back.
	rr := admin.do("GET", "/_/consoles", nil, nil)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/_/login?next=%2F_%2Fconsoles" {
		t.Fatalf("signed out: %d %s", rr.Code, rr.Header().Get("Location"))
	}
	if rr := admin.do("GET", "/_/consoles/waiting", nil, map[string]string{"HX-Request": "true"}); rr.Code != http.StatusUnauthorized || rr.Header().Get("HX-Redirect") == "" {
		t.Errorf("signed out, htmx: %d", rr.Code)
	}
	mustContain(t, admin.do("GET", "/_/login?next=%2F_%2Fconsoles", nil, nil).Body.String(), `name="next" value="/_/consoles"`, `type="password"`)

	saved := signInDelay
	defer func() { signInDelay = saved }()
	signInDelay = 0
	rr = admin.do("POST", "/_/login", url.Values{"key": {"wrong"}, "next": {"/_/consoles"}}, nil)
	if rr.Code != http.StatusUnauthorized || !strings.Contains(rr.Body.String(), "isn&#39;t the admin key") || admin.cookies[adminCookie] != "" {
		t.Errorf("wrong key: %d", rr.Code)
	}
	// Never sent elsewhere after signing in.
	for _, next := range []string{"https://evil.example/", "//evil.example/", `/\evil.example/`} {
		rr = admin.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {next}}, nil)
		if rr.Header().Get("Location") != "/" {
			t.Errorf("next %s: sent to %s", next, rr.Header().Get("Location"))
		}
	}
	rr = admin.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/_/consoles"}}, nil)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/_/consoles" {
		t.Fatalf("right key: %d %s", rr.Code, rr.Header().Get("Location"))
	}
	var c *http.Cookie
	for _, x := range rr.Result().Cookies() {
		if x.Name == adminCookie {
			c = x
		}
	}
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode {
		t.Fatalf("admin cookie %+v", c)
	}

	// Signed in: the admin page, and the Core's tabs at /.
	mustContain(t, admin.do("GET", "/_/consoles", nil, nil).Body.String(), "Pair a console", "Sign out")
	mustContain(t, admin.do("GET", "/", nil, nil).Body.String(), "• DUOTRONIC CORE", "-CONSOLES")

	// A forged or expired session is nobody's; another ADMIN_KEY ends them all.
	for name, v := range map[string]string{
		"forged":  strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10) + ".AAAA",
		"expired": srv.adminToken(time.Now().Add(-time.Minute)),
	} {
		x := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{adminCookie: v}}
		if rr := x.do("GET", "/_/consoles", nil, nil); rr.Code != http.StatusSeeOther {
			t.Errorf("%s session: %d", name, rr.Code)
		}
	}
	token := admin.cookies[adminCookie]
	srv.cfg.AdminKey = "another horse battery staple"
	x := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{adminCookie: token}}
	if rr := x.do("GET", "/_/consoles", nil, nil); rr.Code != http.StatusSeeOther {
		t.Errorf("session outlived its ADMIN_KEY: %d", rr.Code)
	}
	srv.cfg.AdminKey = "correct horse battery staple"

	// Signing out: / is a console's again, and pairs.
	if rr := admin.do("POST", "/_/logout", nil, nil); rr.Code != http.StatusSeeOther {
		t.Errorf("sign out: %d", rr.Code)
	}
	if _, ok := admin.cookies[adminCookie]; ok {
		t.Error("admin cookie kept after signing out")
	}
	mustContain(t, admin.do("GET", "/", nil, nil).Body.String(), "PAIR THIS CONSOLE")

	// Without ADMIN_KEY there's no sign-in.
	srv.cfg.AdminKey = ""
	if rr := admin.do("GET", "/_/login", nil, nil); rr.Code != http.StatusNotFound {
		t.Errorf("sign-in without ADMIN_KEY: %d", rr.Code)
	}
}

// The app's sidebar port answers only Home Assistant's ingress proxy.
func TestIngressHandler(t *testing.T) {
	srv := exampleServer(t)
	h := srv.IngressHandler()
	for addr, want := range map[string]int{"172.30.32.2:41000": http.StatusOK, "192.168.1.100:41000": http.StatusForbidden} {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = addr
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != want {
			t.Errorf("%s: %d, want %d", addr, rr.Code, want)
		}
	}
}

func TestShortAgent(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (Linux; Android 6.0.1) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/49.0.2623.105 Safari/537.36":                  "Chrome 49.0.2623.105",
		"Mozilla/5.0 (iPad; CPU OS 9_3_5 like Mac OS X) AppleWebKit/601.1.46 (KHTML, like Gecko) Version/9.0 Mobile/13G36 Safari/601.1": "Safari 9.0",
		"Mozilla/5.0 (X11; Linux x86_64; rv:52.0) Gecko/20100101 Firefox/52.0":                                                          "Firefox 52.0",
		"": "",
	} {
		if got := shortAgent(ua); got != want {
			t.Errorf("%q: %q, want %q", ua, got, want)
		}
	}
}

// With several sites, a console is paired for one: it opens only that
// site's pages, comes back to the page it was on, and goes where the admin
// moves it.
func TestConsolePlaces(t *testing.T) {
	srv := exampleServer(t)
	srv.SetSite("deck", "deck.yaml", &site.Site{Label: "DECK", Pages: []site.Page{
		{Slug: "one", Title: "One", Banner: "DECK • ONE"}, {Slug: "two", Title: "Two", Banner: "DECK • TWO"}}})
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	kiosk := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}}
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}
	hx := map[string]string{"HX-Request": "true"}

	code := codeRe.FindStringSubmatch(kiosk.do("GET", "/", nil, nil).Body.String())[1]
	consoles := admin.do("GET", "/_/consoles", nil, nil).Body.String()
	mustContain(t, consoles, `<select name="site" required>`, "<option>deck</option>", "<option>ex</option>")
	mustContain(t, admin.do("POST", "/_/consoles/approve", url.Values{"code": {code}, "name": {"Hall"}}, hx).Body.String(), "choose the site it shows")
	mustContain(t, admin.do("POST", "/_/consoles/approve", url.Values{"code": {code}, "name": {"Hall"}, "site": {"deck"}}, hx).Body.String(),
		"Hall is paired: it shows deck", `<option value="deck/one" selected>deck · One</option>`, `<option value="ex/ops">ex · Operations</option>`)
	kiosk.do("GET", "/", nil, nil) // collects its token

	location := func(path string) string {
		rr := kiosk.do("GET", path, nil, nil)
		if rr.Code != http.StatusSeeOther {
			t.Fatalf("GET %s: %d, want a redirect", path, rr.Code)
		}
		return rr.Header().Get("Location")
	}
	if l := location("/"); l != "/deck/one" {
		t.Errorf("/ → %s, want its site's first page", l)
	}
	// Another site's pages send it back to its own; their parts aren't there.
	if l := location("/ex/ops"); l != "/" {
		t.Errorf("another site's page → %s", l)
	}
	if rr := kiosk.do("GET", "/ex/_/cells/ops-0", nil, hx); rr.Code != http.StatusNotFound {
		t.Errorf("another site's cell: %d", rr.Code)
	}
	// It comes back to the page it was on.
	mustContain(t, kiosk.do("GET", "/deck/two", nil, nil).Body.String(), "DECK • TWO", `<base href="/deck/">`, `<a class="home" href="../_/status">LCARS</a>`)
	if l := location("/"); l != "/deck/two" {
		t.Errorf("/ → %s, want the page it was on", l)
	}

	// The admin moves it to another site: its open pages are told to go, and
	// go there.
	devs, _ := store.Devices()
	events, cancel := srv.subscribe(stream{site: "deck", console: devs[0].Hash})
	defer cancel()
	mustContain(t, admin.do("POST", "/_/consoles/place", url.Values{"hash": {devs[0].Hash}, "place": {"ex/thermal"}}, hx).Body.String(),
		"Hall shows ex · Thermal", `<option value="ex/thermal" selected>`)
	select {
	case ev := <-events:
		if ev != evGoto {
			t.Errorf("event %q, want goto", ev)
		}
	default:
		t.Error("its page wasn't told to go")
	}
	if rr := kiosk.do("GET", "/deck/_/goto", nil, hx); rr.Header().Get("HX-Redirect") != "/ex/thermal" {
		t.Errorf("goto → %q", rr.Header().Get("HX-Redirect"))
	}
	mustContain(t, kiosk.do("GET", "/ex/thermal", nil, nil).Body.String(), "EXAMPLE • THERMAL")
	if l := location("/deck/one"); l != "/" {
		t.Errorf("its old site's page → %s", l)
	}
	mustContain(t, admin.do("POST", "/_/consoles/place", url.Values{"hash": {devs[0].Hash}, "place": {"ex/nope"}}, hx).Body.String(), "site ex has no page")

	// Its site gone, it waits on its status for another.
	srv.RemoveSite("ex")
	mustContain(t, kiosk.do("GET", "/", nil, nil).Body.String(), "none: choose this console")
}

// With one site, a console paired before sites (with no site) takes it.
func TestConsoleAdoptsTheOnlySite(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	kiosk := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}}
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}
	code := codeRe.FindStringSubmatch(kiosk.do("GET", "/", nil, nil).Body.String())[1]
	mustContain(t, admin.do("POST", "/_/consoles/approve", url.Values{"code": {code}, "name": {"Hall"}}, map[string]string{"HX-Request": "true"}).Body.String(), "it shows ex")
	kiosk.do("GET", "/", nil, nil)
	devs, _ := store.Devices()
	store.Place(devs[0].Hash, "", "")
	if rr := kiosk.do("GET", "/", nil, nil); rr.Header().Get("Location") != "/ex/ops" {
		t.Errorf("/ → %d %q", rr.Code, rr.Header().Get("Location"))
	}
	if d, _ := store.Lookup(devs[0].Hash); d.Site != "ex" {
		t.Errorf("site %q, want ex", d.Site)
	}
}

// A browser that is both a paired console and signed in as the admin is
// both: it opens every site, and the page it opens, or the admin picks for
// it, is its place, which its pages follow.
func TestAdminsOwnConsole(t *testing.T) {
	srv := exampleServer(t)
	srv.SetSite("deck", "deck.yaml", &site.Site{Label: "DECK", Pages: []site.Page{{Slug: "one", Title: "One", Banner: "DECK • ONE"}}})
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	srv.cfg.AdminKey = "correct horse battery staple"
	srv.cfg.AllowPlainAdmin = true
	saved := signInDelay
	defer func() { signInDelay = saved }()
	signInDelay = 0
	phone := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}}
	hx := map[string]string{"HX-Request": "true"}

	code := codeRe.FindStringSubmatch(phone.do("GET", "/", nil, nil).Body.String())[1]
	phone.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/_/consoles"}}, nil)
	mustContain(t, phone.do("POST", "/_/consoles/approve", url.Values{"code": {code}, "name": {"Phone"}, "site": {"deck"}}, hx).Body.String(), "Phone is paired")
	phone.do("GET", "/deck/one", nil, nil) // collects its token
	devs, _ := store.Devices()
	hash := devs[0].Hash

	// The admin's / is the Core; another site's page opens, and becomes its
	// place.
	mustContain(t, phone.do("GET", "/", nil, nil).Body.String(), "Sites")
	mustContain(t, phone.do("GET", "/ex/ops", nil, nil).Body.String(), "EXAMPLE • OPERATIONS", `hx-trigger="sse:goto"`)
	if d, _ := store.Lookup(hash); d.Site != "ex" || d.Page != "ops" {
		t.Errorf("place %s/%s, want ex/ops", d.Site, d.Page)
	}
	// Its page's stream is the console's, so moving it from the Consoles
	// page reaches it.
	rr := phone.do("POST", "/_/consoles/place", url.Values{"hash": {hash}, "place": {"deck/one"}}, hx)
	mustContain(t, rr.Body.String(), "Phone shows deck · One")
	if rr := phone.do("GET", "/ex/_/goto", nil, hx); rr.Header().Get("HX-Redirect") != "/deck/one" {
		t.Errorf("goto → %q", rr.Header().Get("HX-Redirect"))
	}
}

// Over plain HTTP the sign-in page warns that the key can be read off the
// network, and the session lasts until the browser closes, at most
// adminPlainAge; the Core says the port is plain HTTP until it has HTTPS.
func TestAdminSignInPlainHTTP(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	srv.cfg.AdminKey = "correct horse battery staple"
	srv.cfg.AllowPlainAdmin = true
	plain := &exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}}
	mustContain(t, plain.do("GET", "/_/login", nil, nil).Body.String(), "This page came over plain HTTP", "until it closes, at most 12 hours")
	if body := (&exchange{t: t, h: srv.ConsoleHandler(), cookies: map[string]string{}, tls: true}).do("GET", "/_/login", nil, nil).Body.String(); strings.Contains(body, "plain HTTP") || !strings.Contains(body, "for 30 days") {
		t.Errorf("over HTTPS: %s", body)
	}

	rr := plain.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/"}}, nil)
	var c *http.Cookie
	for _, x := range rr.Result().Cookies() {
		if x.Name == adminCookie {
			c = x
		}
	}
	if c == nil || c.MaxAge != 0 || !c.Expires.IsZero() || c.Secure {
		t.Fatalf("plain HTTP admin cookie %+v", c)
	}
	e, _, _ := strings.Cut(c.Value, ".")
	exp, _ := strconv.ParseInt(e, 10, 64)
	if left := time.Until(time.Unix(exp, 0)); left > adminPlainAge || left < adminPlainAge-time.Minute {
		t.Errorf("plain HTTP session lasts %v", left)
	}

	mustContain(t, plain.do("GET", "/", nil, nil).Body.String(), "serves plain HTTP", "and the admin key as")
	srv.cfg.TLSCert, srv.cfg.TLSKey = "cert.pem", "key.pem"
	secure := &exchange{t: t, h: srv.ConsoleHandler(), cookies: plain.cookies, tls: true}
	if body := secure.do("GET", "/", nil, nil).Body.String(); strings.Contains(body, "serves plain HTTP") {
		t.Error("the Core warns with HTTPS set up")
	}
}

// A console turned away because the codes waiting fill the list is told it
// gets its code shortly, and gets no cookie for a code it doesn't have.
func TestPairingFull(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	for i := range devices.MaxRequests {
		store.Ask("", fmt.Sprintf("192.168.2.%d", i), "")
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.3.1:5000"
	rr := httptest.NewRecorder()
	srv.ConsoleHandler().ServeHTTP(rr, req)
	if body := rr.Body.String(); !strings.Contains(body, "Too many consoles are waiting") || strings.Contains(body, `class="pair-code"`) {
		t.Errorf("full list: %s", body)
	}
	if len(rr.Result().Cookies()) != 0 {
		t.Error("a cookie for no code")
	}
}

// Past 3 wrong admin keys a minute from a device, or 6 from all of them,
// sign-in is refused without the key being checked, until the minute is
// over.
func TestSignInLimit(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	srv.cfg.AdminKey = "9f86d081884c7d659a2feaa0c55ad015"
	srv.cfg.AllowPlainAdmin = true
	saved := signInDelay
	defer func() { signInDelay = saved }()
	signInDelay = 0
	try := func(addr, key string) int {
		req := httptest.NewRequest(http.MethodPost, "/_/login", strings.NewReader(url.Values{"key": {key}, "next": {"/"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = addr + ":5000"
		rr := httptest.NewRecorder()
		srv.ConsoleHandler().ServeHTTP(rr, req)
		return rr.Code
	}
	for range wrongKeysPerDevice {
		if code := try("192.168.1.66", "wrong"); code != http.StatusUnauthorized {
			t.Fatalf("a wrong key: %d", code)
		}
	}
	if code := try("192.168.1.66", srv.cfg.AdminKey); code != http.StatusTooManyRequests {
		t.Errorf("the right key past the device's limit: %d, want 429", code)
	}
	if code := try("192.168.1.50", srv.cfg.AdminKey); code != http.StatusSeeOther {
		t.Errorf("another device: %d", code)
	}
	for i := range wrongKeysOverall - wrongKeysPerDevice {
		try(fmt.Sprintf("192.168.2.%d", i), "wrong")
	}
	if code := try("192.168.1.50", srv.cfg.AdminKey); code != http.StatusTooManyRequests {
		t.Errorf("past the overall limit: %d, want 429", code)
	}
	// A minute on, they are forgotten.
	srv.signIns.mu.Lock()
	for _, ts := range [][]time.Time{srv.signIns.wrong} {
		for i := range ts {
			ts[i] = ts[i].Add(-time.Minute)
		}
	}
	for _, ts := range srv.signIns.byNet {
		for i := range ts {
			ts[i] = ts[i].Add(-time.Minute)
		}
	}
	srv.signIns.mu.Unlock()
	if code := try("192.168.1.66", srv.cfg.AdminKey); code != http.StatusSeeOther {
		t.Errorf("a minute later: %d", code)
	}
}

func TestServerPath(t *testing.T) {
	for p, want := range map[string]string{
		"/_/sse": "/_/sse", "/ex/_/sse": "/_/sse", "/ex/_/cells/c1": "/_/cells/c1",
		"/ex/ops": "/ex/ops", "/a/b/_/sse": "/a/b/_/sse", "/": "/", "": "",
	} {
		if got := serverPath(p); got != want {
			t.Errorf("%q: %q, want %q", p, got, want)
		}
	}
}

// A site's live stream is refused to other sites' pages, as the server's
// is; and a site's background requests from a console that isn't paired
// get "pair first", not the pairing page, and start no code.
func TestSiteBackgroundPaths(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	get := func(path string, hdr map[string]string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		rr := httptest.NewRecorder()
		srv.ConsoleHandler().ServeHTTP(rr, req)
		return rr.Code
	}
	for _, p := range []string{"/_/sse", "/ex/_/sse"} {
		if code := get(p, map[string]string{"Sec-Fetch-Site": "cross-site"}); code != http.StatusForbidden {
			t.Errorf("cross-site %s: %d, want 403", p, code)
		}
	}
	for _, p := range []string{"/ex/_/sse", "/ex/_/cells/c1", "/ex/_/reload"} {
		if code := get(p, nil); code != http.StatusUnauthorized {
			t.Errorf("unpaired %s: %d, want 401", p, code)
		}
	}
	if n := len(store.Requests()); n != 0 {
		t.Errorf("background requests started %d pairing codes", n)
	}
}

// Only a page or a frame loading starts a pairing code: another site's
// image, script or fetch() gets "pair first".
func TestPairingOnlyForPageLoads(t *testing.T) {
	srv := exampleServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	for dest, want := range map[string]int{"image": 401, "script": 401, "empty": 401, "document": 200, "iframe": 200, "": 200} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = fmt.Sprintf("192.168.4.%d:5000", len(dest)) // each its own address
		if dest != "" {
			req.Header.Set("Sec-Fetch-Dest", dest)
		}
		rr := httptest.NewRecorder()
		srv.ConsoleHandler().ServeHTTP(rr, req)
		if rr.Code != want {
			t.Errorf("Sec-Fetch-Dest %q: %d, want %d", dest, rr.Code, want)
		}
	}
	if n := len(store.Requests()); n != 3 {
		t.Errorf("%d codes started, want 3", n)
	}
}
