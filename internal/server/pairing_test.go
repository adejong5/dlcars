package server

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/devices"
)

type exchange struct {
	t       *testing.T
	h       http.Handler
	cookies map[string]string
	tls     bool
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

	rr := kiosk.do("GET", "/ops", nil, nil)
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
	if m := codeRe.FindStringSubmatch(kiosk.do("GET", "/ops", nil, nil).Body.String()); m == nil || m[1] != code {
		t.Errorf("code changed: %v", m)
	}

	// Nothing else gets through; stylesheets and a bare health check do.
	for _, p := range []string{"/", "/_/cells/ops-cell0", "/_/sse", "/_/components"} {
		rr := kiosk.do("GET", p, nil, map[string]string{"HX-Request": "true"})
		if rr.Code != http.StatusUnauthorized || rr.Header().Get("HX-Refresh") != "true" {
			t.Errorf("GET %s unpaired: %d", p, rr.Code)
		}
	}
	if rr := kiosk.do("POST", "/_/action/bridge_lights", nil, map[string]string{"HX-Request": "true"}); rr.Code != http.StatusUnauthorized {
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
	rr = kiosk.do("GET", "/ops", nil, nil)
	if rr.Code != http.StatusSeeOther || rr.Header().Get("Location") != "/ops" {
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
	mustContain(t, kiosk.do("GET", "/ops", nil, nil).Body.String(), "OPERATIONS", `sse-connect="_/sse"`)
	// Its LCARS tab is its status, with its name.
	mustContain(t, kiosk.do("GET", "/", nil, nil).Body.String(), "• STATUS", "Hall, paired", "HTTPS")
	if rr := kiosk.do("GET", "/_/cells/ops-cell0", nil, hx); rr.Code == http.StatusUnauthorized {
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
	if rr := kiosk.do("POST", "/_/action/bridge_lights", nil, map[string]string{"HX-Request": "true", "Sec-Fetch-Site": "cross-site"}); rr.Code != http.StatusForbidden {
		t.Errorf("cross-site action: %d", rr.Code)
	}
	// A console's page doesn't open the admin page.
	if rr := kiosk.do("GET", "/_/consoles", nil, nil); rr.Code != http.StatusNotFound {
		t.Errorf("consoles page for a console: %d", rr.Code)
	}

	// Revoked, it pairs again.
	devs, _ := store.Devices()
	mustContain(t, admin.do("POST", "/_/consoles/revoke", url.Values{"hash": {devs[0].Hash}}, hx).Body.String(), "Hall is unpaired", "No console is paired")
	if m := codeRe.FindStringSubmatch(kiosk.do("GET", "/ops", nil, nil).Body.String()); m == nil {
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

// The add-on's sidebar port answers only Home Assistant's ingress proxy.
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
