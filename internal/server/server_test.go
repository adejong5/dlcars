package server

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

func newTestServer() http.Handler {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rnd, err := render.New(false)
	if err != nil {
		panic(err)
	}
	return New(config.Config{Mock: true, DebugAPI: true}, log, ha.NewMock(), rnd).Handler()
}

func TestCallServiceTogglesMockState(t *testing.T) {
	h := newTestServer()

	body := `{"domain":"switch","service":"turn_on","target":{"entity_id":"switch.test"}}`
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/_/api/call", strings.NewReader(body)))
	if rr.Code != http.StatusOK {
		t.Fatalf("POST /api/call status %d, want 200; body=%s", rr.Code, rr.Body.String())
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/_/api/state/switch.test", nil))
	if !strings.Contains(rr.Body.String(), `"state":"on"`) {
		t.Fatalf("entity not turned on: %s", rr.Body.String())
	}
}

func TestCallServiceValidation(t *testing.T) {
	h := newTestServer()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/_/api/call", strings.NewReader(`{}`)))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("missing domain/service: status %d, want 400", rr.Code)
	}

	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/_/api/call", strings.NewReader(`not json`)))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("bad JSON: status %d, want 400", rr.Code)
	}
}

func TestComponentDemoRenders(t *testing.T) {
	h := newTestServer()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/_/components", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /components status %d", rr.Code)
	}
	body := rr.Body.String()
	for _, s := range []string{`<base href="/">`, `class="pill-gauge"`, `class="bar-chart"`, `class="readout"`, `href="` + render.StaticDir() + `lcars.compat.css"`, "components.compat.css"} {
		if !strings.Contains(body, s) {
			t.Fatalf("demo page missing %q", s)
		}
	}
}

// TestThemeOverlay: THEME adds the color overlay stylesheet after the base
// pair, then the text colors that read on its fills; unset serves the
// classic base only.
func TestThemeOverlay(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rnd, err := render.New(false)
	if err != nil {
		t.Fatal(err)
	}
	h := New(config.Config{Mock: true, Theme: "nemesis-blue"}, log, ha.NewMock(), rnd).Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rr.Body.String()
	sheet := strings.Index(body, `href="`+render.StaticDir()+`theme-nemesis-blue.css"`)
	if sheet < 0 {
		t.Fatal("theme overlay link missing")
	}
	// and after it the text colors that read on the theme's fills
	if text := strings.Index(body, "<style>"+string(render.ThemeTextCSS("nemesis-blue"))+"</style>"); text < sheet {
		t.Fatal("the theme's text colors don't follow its stylesheet")
	}

	rr = httptest.NewRecorder()
	newTestServer().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/", nil))
	if strings.Contains(rr.Body.String(), "static/theme-") {
		t.Fatal("theme overlay linked with no THEME set")
	}

	// the overlay files themselves are served
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/_/static/theme-nemesis-blue.css", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("theme stylesheet not served: %d", rr.Code)
	}
}

// Only the sidebar's port takes Home Assistant's ingress prefix: on the
// consoles' port, with pairing or without, X-Ingress-Path changes nothing.
func TestIngressBase(t *testing.T) {
	srv := exampleServer(t)
	page := func(h http.Handler) string {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Ingress-Path", "/api/hassio_ingress/xyz/")
		req.Host = "192.168.1.100:8080"
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		return rr.Body.String()
	}
	if !strings.Contains(page(srv.sidebarHandler()), `<base href="/api/hassio_ingress/xyz/">`) {
		t.Error("sidebar: ingress base href not applied")
	}
	if !strings.Contains(page(srv.ConsoleHandler()), `<base href="/">`) {
		t.Error("consoles' port without pairing took the ingress prefix")
	}
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	if strings.Contains(page(srv.ConsoleHandler()), "hassio_ingress") {
		t.Error("consoles' port with pairing took the ingress prefix")
	}
}

// Without pairing, the consoles' port answers only the local network's
// names for it: a page elsewhere that points its own name at the server
// (DNS rebinding) gets nothing. With pairing, the cookies keep it out.
func TestConsolePortHosts(t *testing.T) {
	for _, addon := range []bool{false, true} {
		srv := exampleServerWith(t, config.Config{Addon: addon, AllowedHosts: []string{"lcars.example.com"}})
		for host, want := range map[string]int{"192.168.1.100:8080": 200, "dlcars.local:8080": 200, "lcars.example.com": 200, "evil.example": 403} {
			req := httptest.NewRequest(http.MethodGet, "/_/status", nil)
			req.Host = host
			rr := httptest.NewRecorder()
			srv.ConsoleHandler().ServeHTTP(rr, req)
			if rr.Code != want {
				t.Errorf("addon %v, host %s: %d, want %d", addon, host, rr.Code, want)
			}
		}
	}
}

// TestSSEStreamsThroughMiddleware guards against the logging middleware's
// ResponseWriter wrapper breaking http.ResponseController: without Unwrap, the
// stream never flushes and the client hangs with 0 bytes received. Uses a real
// server so the flush actually crosses a socket.
func TestSSEStreams(t *testing.T) {
	ts := httptest.NewServer(newTestServer())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/_/sse", nil)
	req.Header.Set("Accept-Encoding", "gzip") // the stream stays plain all the same
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /sse: %v", err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("SSE Content-Type = %q", ct)
	}
	if ce := resp.Header.Get("Content-Encoding"); ce != "" {
		t.Fatalf("SSE Content-Encoding = %q", ce)
	}

	// The handler writes ": connected" and flushes immediately; if flushing were
	// broken this read would block until the context deadline instead.
	line, err := bufio.NewReader(resp.Body).ReadString('\n')
	if err != nil {
		t.Fatalf("reading first SSE flush: %v", err)
	}
	if !strings.Contains(line, "connected") {
		t.Fatalf("first SSE line = %q, want the connected comment", line)
	}
}

func TestHealthz(t *testing.T) {
	h := newTestServer()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"status":"ok"`) {
		t.Fatalf("healthz: %d %s", rr.Code, rr.Body.String())
	}
}

// htmxPost builds a POST the way htmx sends it (HX-Request: true), as the real
// control buttons do.
func htmxPost(target string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, target, nil)
	req.Header.Set("HX-Request", "true")
	return req
}

// demoControlServer serves a site with one control, "demo".
func demoControlServer(t *testing.T) http.Handler {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rnd, err := render.New(false)
	if err != nil {
		t.Fatal(err)
	}
	srv := New(config.Config{Mock: true}, log, ha.NewMock(), rnd)
	t.Cleanup(srv.Close)
	srv.SetSite("ex", "site.yaml", &site.Site{Label: "TEST", Controls: []site.Control{{ID: "demo", Label: "Demo", Domain: "switch", Entity: "switch.demo", Look: site.DefaultButtonLook}}})
	return srv.Handler()
}

func TestActionAcceptsHtmx(t *testing.T) {
	h := demoControlServer(t)

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, htmxPost("/ex/_/action/demo"))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `hx-post="_/action/demo?look=0"`) {
		t.Fatalf("htmx action: %d %s", rr.Code, rr.Body.String())
	}

	// a same-origin browser request (modern headers) is also accepted
	req := htmxPost("/ex/_/action/demo")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("same-origin htmx action: %d", rr.Code)
	}
}

// TestActionRejectsCSRF: a control must not be triggerable from another site,
// whether by a plain cross-site form (no HX-Request header, as an old browser
// would send it with no Sec-Fetch-Site) or by a request a modern browser marks
// as cross-site.
func TestActionRejectsCSRF(t *testing.T) {
	h := demoControlServer(t)

	cases := map[string]func(*http.Request){
		"plain form, old browser": func(r *http.Request) { r.Header.Del("HX-Request") },
		"cross-site, modern":      func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") },
		"foreign Origin":          func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") },
	}
	for name, mutate := range cases {
		req := htmxPost("/ex/_/action/demo")
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		mutate(req)
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, req)
		if rr.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, rr.Code)
		}
	}
}

func TestDebugAPIRejectsCrossSite(t *testing.T) {
	h := newTestServer()
	body := `{"domain":"switch","service":"turn_on","target":{"entity_id":"switch.test"}}`
	req := httptest.NewRequest(http.MethodPost, "/_/api/call", strings.NewReader(body))
	req.Header.Set("Content-Type", "text/plain")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Fatalf("cross-site /api/call: status %d, want 403", rr.Code)
	}
}

// exampleServer serves examples/site.yaml from fixed mock data.
func exampleServer(t *testing.T) *Server {
	t.Helper()
	return exampleServerWith(t, config.Config{})
}

// exampleServerWith is exampleServer with cfg's settings besides.
func exampleServerWith(t *testing.T, cfg config.Config) *Server {
	t.Helper()
	st, err := site.LoadFile("../../examples/site.yaml")
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rnd, err := render.New(false)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Mock, cfg.SitePath = true, "examples/site.yaml"
	srv := New(cfg, log, ha.NewMock(), rnd)
	t.Cleanup(srv.Close)
	srv.SetSite("ex", "site.yaml", st)
	return srv
}

// With pairing, the debug API is the signed-in admin's: a paired console
// presses its site's controls and can't call any other service.
func TestDebugAPIIsTheAdmins(t *testing.T) {
	srv := exampleServerWith(t, config.Config{DebugAPI: true})
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	srv.cfg.AdminKey = "correct horse battery staple"
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}
	kiosk, _ := pairConsole(t, srv, admin, "Bridge", "ex", "")
	do := func(x *exchange, method, path, body string) int {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if x.tls {
			req.TLS = &tls.ConnectionState{}
		}
		for k, v := range x.cookies {
			req.AddCookie(&http.Cookie{Name: k, Value: v})
		}
		rr := httptest.NewRecorder()
		x.h.ServeHTTP(rr, req)
		return rr.Code
	}
	body := `{"domain":"switch","service":"turn_on","target":{"entity_id":"switch.shields"}}`
	for _, c := range []struct{ method, path, body string }{
		{"POST", "/_/api/call", body}, {"GET", "/_/api/states", ""}, {"GET", "/_/api/state/switch.shields", ""},
	} {
		if code := do(kiosk, c.method, c.path, c.body); code != http.StatusForbidden {
			t.Errorf("paired console %s %s: %d, want 403", c.method, c.path, code)
		}
	}

	signed := &exchange{t: t, h: srv.AdminHandler(), cookies: map[string]string{}, tls: true}
	signed.do("POST", "/_/login", url.Values{"key": {srv.cfg.AdminKey}, "next": {"/"}}, nil)
	if code := do(signed, "POST", "/_/api/call", body); code != http.StatusOK {
		t.Errorf("signed-in admin: %d", code)
	}
	if code := do(admin, "GET", "/_/api/states", ""); code != http.StatusOK {
		t.Errorf("Home Assistant's sidebar: %d", code)
	}
}

func TestSitePagesRender(t *testing.T) {
	h := exampleServer(t).Handler()
	for _, slug := range []string{"ops", "thermal", "systems", "history"} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/ex/"+slug, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET /%s: %d", slug, rr.Code)
		}
		body := rr.Body.String()
		for _, s := range []string{`class="banner">Example • `, `sse-connect="_/sse?boot=` + render.BootID() + `&amp;page=` + slug + `&amp;theme="`, `hx-trigger="sse:reload"`, `href="` + slug + `"`, `<a class="home" href="../">LCARS</a>`} {
			if !strings.Contains(body, s) {
				t.Errorf("/%s missing %q", slug, s)
			}
		}
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/ex/nope", nil))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("unknown page: %d", rr.Code)
	}
}

// A dashboard is laid out for its page's screen: stylesheets resolved for
// that size and a script that scales it to the window. The Core's pages
// use the plain stylesheets and fit the window.
func TestDashboardScreen(t *testing.T) {
	h := exampleServer(t).Handler()
	get := func(path string) string {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rr.Code)
		}
		return rr.Body.String()
	}
	dash := get("/ex/ops")
	for _, want := range []string{`href="` + render.SizedDir(1920, 1080) + `lcars.compat.css"`, `href="` + render.SizedDir(1920, 1080) + `components.compat.css"`,
		"html { width: 1920px; height: 1080px;", `<html lang="en" class="sized" data-screen-w="1920" data-screen-h="1080">`,
		`<script src="` + render.StaticDir() + `page.js" defer></script>`} {
		if !strings.Contains(dash, want) {
			t.Errorf("/ops missing %q", want)
		}
	}
	pages := get("/_/pages")
	if !strings.Contains(pages, `href="`+render.StaticDir()+`lcars.compat.css"`) || strings.Contains(pages, "data-screen-w") || strings.Contains(pages, `class="sized"`) {
		t.Error("the Core's pages should use the plain stylesheets and no scaling")
	}
	if !strings.Contains(pages, "<td>1920x1080</td>") {
		t.Error("the Pages tab should show each page's screen")
	}
	if css := get("/_/static/1920x1080/components.compat.css"); strings.Contains(css, "@media (m") || strings.Contains(css, "html.sized") {
		t.Error("the 1920x1080 stylesheet should have no size media queries and the theme's text size")
	}
	// Under 1080px tall the frame and text shrink in steps; the nested width
	// blocks keep a narrow screen's smaller values.
	for size, want := range map[string][]string{
		"1366x768": {"html.sized { font-size: 17px; }", "--bar-width: 150px;"},
		"500x700":  {"html.sized { font-size: 17px; }", "--bar-width: 62px;"},
		"1024x600": {"html.sized { font-size: 15px; }", "--bar-width: 120px;"},
	} {
		css := get("/_/static/" + size + "/components.compat.css")
		for _, w := range want {
			if !strings.Contains(css, w) {
				t.Errorf("%s stylesheet missing %q", size, w)
			}
		}
	}
}

func TestSiteCellsAndActions(t *testing.T) {
	h := exampleServer(t).Handler()
	for _, path := range []string{"/ex/_/cells/ops-0", "/ex/_/cells/thermal-0", "/ex/_/cells/systems-casc0"} {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK || rr.Body.Len() == 0 {
			t.Errorf("GET %s: %d", path, rr.Code)
		}
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, htmxPost("/ex/_/action/bridge?s=pill"))
	if body := rr.Body.String(); rr.Code != http.StatusOK || !strings.Contains(body, `class="pill pill-toggle`) || !strings.Contains(body, "Bridge") {
		t.Fatalf("pill action: %d %s", rr.Code, body)
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, htmxPost("/ex/_/action/nope"))
	if rr.Code != http.StatusNotFound {
		t.Fatalf("unknown action: %d", rr.Code)
	}
}

// TestSiteReload: swapping the site serves the new pages, and open SSE
// streams get a reload event; /reload tells htmx to refresh the page.
func TestSiteReload(t *testing.T) {
	srv := exampleServer(t)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/_/sse", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // ": connected"

	srv.SetSite("ex", "site.yaml", &site.Site{Label: "NEW", Pages: []site.Page{{Slug: "fresh", Title: "Fresh", Banner: "NEW • FRESH"}}})
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("no reload event: %v", err)
		}
		if line == "event: reload\n" {
			break
		}
	}

	if r, _ := http.Get(ts.URL + "/ex/fresh"); r.StatusCode != http.StatusOK {
		t.Fatalf("new page: %d", r.StatusCode)
	}
	if r, _ := http.Get(ts.URL + "/ex/ops"); r.StatusCode != http.StatusNotFound {
		t.Fatalf("old page still served: %d", r.StatusCode)
	}
	r, _ := http.Get(ts.URL + "/_/reload")
	if r.Header.Get("HX-Refresh") != "true" {
		t.Fatal("/reload did not ask htmx to refresh")
	}
}

func TestHealthzReportsSiteErrors(t *testing.T) {
	srv := exampleServer(t)
	srv.SetSiteError("ex", "site.yaml", errors.New("site.yaml:4: unknown setting \"titel\"\nsite.yaml:9: bad"))
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	body := rr.Body.String()
	if !strings.Contains(body, `"pages":5`) || !strings.Contains(body, `site.yaml:9: bad`) {
		t.Fatalf("healthz: %s", body)
	}
}

func TestHealthzReportsSiteWarnings(t *testing.T) {
	srv := exampleServer(t)
	srv.SetSiteWarnings("ex", []string{"site.yaml:12: entity sensor.x is not in Home Assistant"})
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if body := rr.Body.String(); !strings.Contains(body, `"warnings":["site.yaml:12: entity sensor.x is not in Home Assistant"]`) {
		t.Fatalf("healthz: %s", body)
	}
}

// TestTwoStateCell: an on/off cell carries the toggle-color layer, and its
// animation (blink_on) moves its value, colors unchanged.
func TestTwoStateCell(t *testing.T) {
	srv := exampleServer(t)
	h := srv.Handler()
	// ops-3 is Airlock 2 (ops-0 and ops-1 are the panel's cells): binary_sensor.airlock_2 with [opened, blink_on]
	srv.src.CallService("binary_sensor", "turn_on", nil, map[string]any{"entity_id": "binary_sensor.airlock_2"})
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/ex/_/cells/ops-3", nil))
	body := rr.Body.String()
	for _, s := range []string{`class="cell-lit lit-on"`, `class="val val-word anim-blink">Open`} {
		if !strings.Contains(body, s) {
			t.Fatalf("airlock cell missing %q: %s", s, body)
		}
	}
	srv.src.CallService("binary_sensor", "turn_off", nil, map[string]any{"entity_id": "binary_sensor.airlock_2"})
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/ex/_/cells/ops-3", nil))
	if body := rr.Body.String(); !strings.Contains(body, "lit-off") || strings.Contains(body, "anim-") {
		t.Fatalf("closed airlock: %s", body)
	}
}

func TestCascadePhase(t *testing.T) {
	for ms, want := range map[int64]string{12000: "200ms", 12500: "-300ms", 17999: "-5799ms"} {
		if got := cascadePhase(time.UnixMilli(ms)); got != want {
			t.Errorf("cascadePhase(%d) = %s, want %s", ms, got, want)
		}
	}
}

// Live cascade cells carry the clock's phase, so a re-render continues the
// color cycle instead of restarting it dark.
func TestCascadeCellsJoinTheCycle(t *testing.T) {
	h := exampleServer(t).Handler()
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/ex/systems", nil))
	body := rr.Body.String()
	if n := strings.Count(body, `style="animation-delay:`); n != 6 {
		t.Fatalf("%d cascade cells with an animation-delay, want 6", n)
	}
}

// A page holds each chart's box, which asks for its drawing at its size
// when it loads and then on its refresh, which each drawing says
// (X-Redraw-After); pies, donuts and gauges also with each state change. The drawing is ECharts' SVG, with the chart's ids and
// references to them its own (the page's <base href> would break url(#id)).
func TestSiteCharts(t *testing.T) {
	srv := exampleServer(t)
	h := srv.Handler()
	page := get(t, h, "/ex/history", nil)
	mustContain(t, page,
		`<div class="chart" id="history-chart0" hx-get="_/cells/history-chart0" hx-trigger="load, resized, redraw">`,
		`id="history-chart3"`, `style="height:10rem"`)
	rec := serve(t, srv, httptest.NewRequest("GET", "/ex/_/cells/history-chart0?w=640&h=240", nil))
	if got := rec.Header().Get("X-Redraw-After"); got != "288" {
		t.Errorf("a chart over 24h: drawn again after %q seconds, want 288", got)
	}
	svg := rec.Body.String()
	mustContain(t, svg, `<svg width="640" height="240"`, ">DECK 1<", ">Warm<", "url(history#history-chart0-")
	if strings.Contains(svg, "url(#") || strings.Contains(svg, `id="zr`) {
		t.Error("a chart's ids must be its own, and its references go through its page")
	}
	mustContain(t, get(t, h, "/ex/_/cells/history-chart3?w=640&h=240", nil), ">ENVIRONMENT<")
	if _, ok := exIndex(srv).elemsByEntity["sensor.warp_core_output"]; ok {
		t.Error("a chart series is not an SSE swap target")
	}
	if _, ok := exIndex(srv).chartsByEnt["sensor.deck_1_temperature"]; ok {
		t.Error("a time chart is redrawn by its poll, not with each state change")
	}

	// A gauge and a donut show current states, and redraw with them.
	page = get(t, h, "/ex/systems", nil)
	mustContain(t, page, `hx-trigger="load, resized, redraw, sse:systems-chart0 delay:200ms, dlcars-alert from:body"`)
	if got := serve(t, srv, httptest.NewRequest("GET", "/ex/_/cells/systems-chart0", nil)).Header().Get("X-Redraw-After"); got != "60" {
		t.Errorf("a gauge: drawn again after %q seconds, want 60", got)
	}
	mustContain(t, get(t, h, "/ex/_/cells/systems-chart0?w=400&h=240", nil), "CORE 1: ", "CORE 2: ")
	mustContain(t, get(t, h, "/ex/_/cells/systems-chart1", nil), `<svg width="600" height="200"`, ">LIFE SUPPORT<")
	if ids := exIndex(srv).chartsByEnt["sensor.shield_power"]; len(ids) != 1 || ids[0] != "systems-chart1" {
		t.Errorf("donut SSE targets %v", ids)
	}

	// The component demo draws its own mock history.
	mustContain(t, get(t, h, "/_/cells/components-chart?w=500&h=200", nil), `<svg width="500" height="200"`, ">Warm<")
}

// TestSitePanels: every page draws the site's panels before its frame, inside
// the SSE connection: sections as live elements, a sidebar's labels, page links
// (the current page lit) and controls; a sidebar control answers with its
// sidebar variant. The Core has none.
func TestSitePanels(t *testing.T) {
	st, err := site.Parse("site.yaml", []byte(`
controls:
  shields: { name: Shields, entity: switch.shields }
panels:
  - - type: cells
      items:
        - { entity: sensor.crew, name: Crew }
  - buttons:
      - { name: 11-1524 }
      - { tap_action: { action: navigate, navigation_path: /b } }
      - { control: shields }
pages:
  - path: a
    title: A
    columns:
      - - type: cells
          items:
            - { entity: sensor.x, name: X }
  - path: b
    title: Bee
    columns:
      - - type: cells
          items:
            - { entity: sensor.y, name: Y }
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("ex", "site.yaml", st)
	h := srv.Handler()
	get := func(path string) string {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		if rr.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", path, rr.Code)
		}
		return rr.Body.String()
	}
	a := get("/ex/a")
	mustContain(t, a,
		`<body hx-ext="sse" sse-connect="_/sse?boot=`+render.BootID()+`&amp;page=a&amp;theme=">`,
		`<section class="site-panel dash-live">`,
		`id="a-0" sse-swap="a-0"`, // the panel's cell, numbered first
		`id="a-1" sse-swap="a-1"`, // then the page's own
		`<section class="site-panel site-sidebar">`,
		`<div class="side-button side-label" style="background-color:var(--block-4-fill);color:var(--block-4-text, black)">11-1524</div>`,
		`<a class="side-button" href="b" style="background-color:var(--block-5-fill);color:var(--block-5-text, black)">Bee</a>`,
		`<span class="side-slot" sse-swap="side-shields-0">`,
		`hx-post="_/action/shields?s=side&amp;look=0"`,
	)
	if !strings.Contains(a, "Crew") || strings.Index(a, "site-panel") > strings.Index(a, `class="frame`) {
		t.Fatal("the panels are not drawn before the frame")
	}
	mustContain(t, get("/ex/b"), `<a class="side-button here" href="b"`)
	if strings.Contains(get("/"), "site-panel") {
		t.Fatal("the Core draws the site's panels")
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, htmxPost("/ex/_/action/shields?s=side"))
	if body := rr.Body.String(); rr.Code != http.StatusOK || !strings.Contains(body, `class="side-button side-toggle toggle-`) {
		t.Fatalf("side action: %d %s", rr.Code, body)
	}
}

// exIndex is the test site's index.
func exIndex(srv *Server) *index {
	ix, _ := srv.siteIndex("ex")
	return ix
}

// Every response says not to sniff types and allows no <base> or plugin
// content from elsewhere; the admin's pages may be framed only by their
// own origin, a site's pages anywhere; and htmx runs no code from
// attributes or swapped-in content.
func TestSecurityHeaders(t *testing.T) {
	srv := exampleServer(t)
	for _, h := range []http.Handler{srv.Handler(), srv.ConsoleHandler()} {
		for path, framed := range map[string]bool{"/": false, "/_/pages": false, "/_/consoles": false, "/ex/ops": true, "/_/static/htmx.min.js": true} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.Host = "192.168.1.100:8080"
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, req)
			csp := rr.Header().Get("Content-Security-Policy")
			if rr.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(csp, "script-src 'self'") || !strings.Contains(csp, "img-src 'self' data: blob:;") || !strings.Contains(csp, "base-uri 'self'") || !strings.Contains(csp, "object-src 'none'") {
				t.Errorf("%s: %v", path, rr.Header())
			}
			if limited := strings.Contains(csp, "frame-ancestors 'self'") && rr.Header().Get("X-Frame-Options") == "SAMEORIGIN"; limited == framed {
				t.Errorf("%s: framing limited %v", path, limited)
			}
		}
	}
	mustContain(t, get(t, srv.Handler(), "/ex/ops", nil), `"allowEval":false`, `"allowScriptTags":false`)

	// The admin port's pages are all the admin's, a site's included, and
	// so is its sign-in page before anyone signs in.
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	srv.cfg.AdminKey = "correct horse battery staple"
	cookie := ""
	for _, path := range []string{"/_/login", "/", "/ex/ops", "/_/static/htmx.min.js"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "192.168.1.100:8443"
		req.TLS = &tls.ConnectionState{}
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: adminCookie, Value: cookie})
		}
		rr := httptest.NewRecorder()
		srv.AdminHandler().ServeHTTP(rr, req)
		csp := rr.Header().Get("Content-Security-Policy")
		if rr.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(csp, "object-src 'none'") ||
			!strings.Contains(csp, "frame-ancestors 'self'") || rr.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
			t.Errorf("admin port %s: %v", path, rr.Header())
		}
		cookie = srv.adminToken(time.Now().Add(time.Hour)) // signed in from here on
	}
}

// The site block (01) opens the site's first page, from any of its pages
// and from the Core when it shows one site.
func TestSiteBlockLink(t *testing.T) {
	srv := exampleServer(t)
	h := srv.Handler()
	for _, page := range []string{"/ex/ops", "/ex/thermal"} {
		mustContain(t, get(t, h, page, nil), `<a class="site-block" href="ops">01<span class="block-code">-`)
	}
	mustContain(t, get(t, h, "/_/pages", nil), `<a class="site-block" href="ex/ops">01`)
}
