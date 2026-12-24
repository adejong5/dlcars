package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// overlaySite serves site t with alert_overlay set to overlay ("": not
// set).
func overlaySite(t *testing.T, overlay string) *Server {
	t.Helper()
	srv := exampleServer(t)
	yml := "title: T\n"
	if overlay != "" {
		yml += "alert_overlay:\n" + overlay + "\n"
	}
	yml += "pages:\n  - { path: a, title: A, columns: [[{ heading: H, type: cells, items: [{ entity: sensor.x }] }]] }\n"
	st, err := site.Parse("t.yaml", []byte(yml))
	if err != nil {
		t.Fatal(err)
	}
	srv.SetSite("t", "t.yaml", st)
	return srv
}

// cookieReq is a request with the cookies named in pairs.
func cookieReq(method, path string, form url.Values, cookies ...string) *http.Request {
	var req *http.Request
	if form != nil {
		req = httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = httptest.NewRequest(method, path, nil)
	}
	req.Header.Set("HX-Request", "true")
	for i := 0; i+1 < len(cookies); i += 2 {
		req.AddCookie(&http.Cookie{Name: cookies[i], Value: cookies[i+1]})
	}
	return req
}

func serve(t *testing.T, srv *Server, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("%s %s: %d %s", req.Method, req.URL, rr.Code, rr.Body)
	}
	return rr
}

func cookie(rr *httptest.ResponseRecorder, name string) (*http.Cookie, bool) {
	for _, c := range rr.Result().Cookies() {
		if c.Name == name {
			return c, true
		}
	}
	return nil, false
}

// During an alert a page shows LCARdS's alert symbol over it; a tap
// dismisses it on that screen only, until the mode changes.
func TestAlertOverlay(t *testing.T) {
	srv := overlaySite(t, "")
	page := func(cookies ...string) string {
		return serve(t, srv, cookieReq("GET", "/t/a", nil, cookies...)).Body.String()
	}
	mustContain(t, page(), `<div id="alert-overlay"></div>`, `hx-trigger="sse:alert-message"`)

	setAlertMode(t, srv, "red_alert")
	rr := serve(t, srv, cookieReq("GET", "/t/_/alert", nil, alertCookie, alertGreen))
	body := rr.Body.String()
	mustContain(t, body, `<div id="alert-overlay" hx-swap-oob="true">`, `class="alert-overlay alert-red_alert"`,
		">ALERT</text>", ">CONDITION: RED</text>", `class="alert-backdrop" hx-post="_/alert/dismiss" hx-vals='{"mode":"red_alert"}'`)
	if strings.Contains(body, "load delay") {
		t.Error("dismiss mode starts a timer")
	}
	mustContain(t, page(alertCookie, "red_alert"), `class="alert-overlay alert-red_alert"`)

	// Dismissed: gone on this screen, the alert still up.
	form := url.Values{"mode": {"red_alert"}}
	rr = serve(t, srv, cookieReq("POST", "/t/_/alert/dismiss", form, alertCookie, "red_alert"))
	if c, ok := cookie(rr, alertDismissed); !ok || c.Value != "red_alert" {
		t.Errorf("dismiss cookie %v", c)
	}
	if b := rr.Body.String(); b != `<div id="alert-overlay"></div>` {
		t.Errorf("dismiss answer %s", b)
	}
	if srv.helperAlert() != "red_alert" {
		t.Error("dismiss cleared the alert")
	}
	if strings.Contains(page(alertCookie, "red_alert", alertDismissed, "red_alert"), "alert-overlay alert-") {
		t.Error("a dismissed alert shows again on reload")
	}

	// A new mode shows again, and forgets the dismiss.
	setAlertMode(t, srv, "yellow_alert")
	rr = serve(t, srv, cookieReq("GET", "/t/_/alert", nil, alertCookie, "red_alert", alertDismissed, "red_alert"))
	mustContain(t, rr.Body.String(), `class="alert-overlay alert-yellow_alert"`, "CONDITION: YELLOW")
	if c, ok := cookie(rr, alertDismissed); !ok || c.MaxAge >= 0 {
		t.Error("a new mode keeps the dismiss")
	}

	// A dismiss of a mode no longer shown does nothing.
	rr = serve(t, srv, cookieReq("POST", "/t/_/alert/dismiss", form, alertCookie, "yellow_alert"))
	if _, ok := cookie(rr, alertDismissed); ok {
		t.Error("a stale dismiss was kept")
	}

	// Without HX-Request, a dismiss is refused.
	req := cookieReq("POST", "/t/_/alert/dismiss", form, alertCookie, "yellow_alert")
	req.Header.Del("HX-Request")
	rr = httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Errorf("dismiss without HX-Request: %d", rr.Code)
	}
}

// A reset dismiss clears the alert everywhere; the auto modes dismiss on a
// timer, a condition's own over the overlay's.
func TestAlertOverlayReset(t *testing.T) {
	srv := overlaySite(t, "  dismiss_mode: auto-reset\n  auto_dismiss_seconds: 30\n  conditions:\n    red_alert: { auto_dismiss_seconds: 15 }")
	setAlertMode(t, srv, "red_alert")
	body := serve(t, srv, cookieReq("GET", "/t/a", nil, alertCookie, "red_alert")).Body.String()
	mustContain(t, body, `hx-trigger="load delay:15s"`)
	setAlertMode(t, srv, "blue_alert")
	mustContain(t, serve(t, srv, cookieReq("GET", "/t/a", nil, alertCookie, "blue_alert")).Body.String(), `hx-trigger="load delay:30s"`)

	serve(t, srv, cookieReq("POST", "/t/_/alert/dismiss", url.Values{"mode": {"blue_alert"}}, alertCookie, "blue_alert"))
	if m := srv.helperAlert(); m != alertGreen {
		t.Errorf("reset left %s", m)
	}
}

// The band, LCARdS's alert text, the message helper, and the overlay off.
func TestAlertOverlaySettings(t *testing.T) {
	srv := overlaySite(t, `  display: band
  band: { position: 70%, height: 40px }
  alert_button: { text: { alert_text: { content: RED ALERT } } }
  conditions:
    blue_alert:
      display: overlay
      alert_button: { text: { sub_text: { content: "{{ states('input_text.lcards_alert_message') }}" } } }`)
	setAlertMode(t, srv, "red_alert")
	body := serve(t, srv, cookieReq("GET", "/t/a", nil, alertCookie, "red_alert")).Body.String()
	mustContain(t, body, `alert-red_alert alert-banded`, `class="alert-band" style="top: 70%"`,
		`style="height: 40px; margin-top: -20px"`, `width: 217px; height: 160px`, ">RED ALERT</text>", ">CONDITION: RED</text>")

	setAlertMode(t, srv, "blue_alert")
	body = serve(t, srv, cookieReq("GET", "/t/a", nil, alertCookie, "blue_alert")).Body.String()
	mustContain(t, body, `class="alert-backdrop"`, ">CONDITION: BLUE</text>") // the helper empty
	srv.src.CallService("input_text", "set_value", map[string]any{"value": "SECURITY LOCKDOWN"}, map[string]any{"entity_id": "input_text.lcards_alert_message"})
	srv.tpl.Settle()
	ix, _ := srv.siteIndex("t")
	msg := tpl.ID(ix.site.Overlay.Conditions["blue_alert"].SubTextTpl)
	if ev := srv.alertEvent(httptest.NewRequest("GET", "/", nil), "t", msg); ev != evAlertMessage {
		t.Errorf("message event %q", ev)
	}
	// Only a console that shows the text is sent it.
	if ev := srv.alertEvent(cookieReq("GET", "/t/a", nil, alertDismissed, "blue_alert"), "t", msg); ev != "" {
		t.Errorf("dismissed: message event %q", ev)
	}
	setAlertMode(t, srv, "red_alert")
	if ev := srv.alertEvent(httptest.NewRequest("GET", "/", nil), "t", msg); ev != "" {
		t.Errorf("another condition's text: message event %q", ev)
	}
	setAlertMode(t, srv, alertGreen)
	if ev := srv.alertEvent(httptest.NewRequest("GET", "/", nil), "t", msg); ev != "" {
		t.Errorf("no alert: message event %q", ev)
	}
	setAlertMode(t, srv, "blue_alert")
	if !ix.shows(msg) {
		t.Error("the stream doesn't follow the message's template")
	}
	rr := serve(t, srv, cookieReq("GET", "/t/_/alert?msg=1", nil, alertCookie, "blue_alert"))
	mustContain(t, rr.Body.String(), `<div id="alert-overlay">`, ">SECURITY LOCKDOWN</text>")
	if rr.Header().Get("HX-Trigger") != "" {
		t.Error("a message change redraws the charts")
	}

	off := overlaySite(t, "  false")
	setAlertMode(t, off, "red_alert")
	body = serve(t, off, cookieReq("GET", "/t/a", nil, alertCookie, "red_alert")).Body.String()
	mustContain(t, body, "--orange: #e61800;", `<div id="alert-overlay"></div>`)
}

// A text's template that fails shows in the Core, until it renders.
func TestAlertOverlayTemplateProblem(t *testing.T) {
	srv := overlaySite(t, `  alert_button: { text: { sub_text: { content: "{{ states('sensor.a') | float * 2 }}" } } }`)
	srv.tpl.Settle()
	want := "the template failed (Jinja2 templates need Home Assistant"
	deadline := time.Now().Add(5 * time.Second)
	for {
		var w []string
		for _, st := range srv.siteList() {
			if st.Name == "t" {
				w = st.Warnings
			}
		}
		if len(w) == 1 && strings.Contains(w[0], want) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("warnings %v, want one with %q", w, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
	setAlertMode(t, srv, "red_alert")
	body := serve(t, srv, cookieReq("GET", "/t/a", nil, alertCookie, "red_alert")).Body.String()
	mustContain(t, body, ">CONDITION: RED</text>") // its default
}
