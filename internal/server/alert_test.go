package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

// alertGet asks for path with the alert cookie set to mode ("": none),
// and returns the answer.
func alertGet(t *testing.T, srv *Server, path, mode string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if mode != "" {
		req.AddCookie(&http.Cookie{Name: alertCookie, Value: mode})
	}
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET %s: %d", path, rr.Code)
	}
	return rr
}

// taken is the mode an answer had the browser take; "" if none.
func taken(rr *httptest.ResponseRecorder) string {
	for _, c := range rr.Result().Cookies() {
		if c.Name == alertCookie {
			return c.Value
		}
	}
	return ""
}

func setAlertMode(t *testing.T, srv *Server, mode string) {
	t.Helper()
	if err := srv.src.CallService("lcards", "set_alert_mode", map[string]any{"mode": mode}, nil); err != nil {
		t.Fatal(err)
	}
}

// normalAnswer is _/alert's answer for normal colors: no recoloring, and
// no overlay.
const normalAnswer = `<style id="alert-colors"></style><div id="alert-overlay" hx-swap-oob="true"></div>`

// A site that follows LCARdS's alert mode recolors its pages with LCARdS's
// transform when the mode changes; a page opened during an alert follows
// LCARdS's auto switch, and the server's own reloads keep what it shows.
func TestAlertFollow(t *testing.T) {
	srv := exampleServer(t)

	// Normal: no colors, but the page listens for a change.
	rr := alertGet(t, srv, "/ex/ops", "")
	mustContain(t, rr.Body.String(), `<style id="alert-colors"></style>`,
		`hx-get="_/alert?page=ops" hx-trigger="sse:alert" hx-target="#alert-colors" hx-swap="outerHTML"`,
		`hx-get="_/alert?lab=1&amp;page=ops" hx-trigger="sse:alert-lab"`)
	if m := taken(rr); m != alertGreen {
		t.Errorf("took %q", m)
	}
	if ev := srv.alertEvent(httptest.NewRequest("GET", "/", nil), "ex", alertEntity); ev != evAlert {
		t.Errorf("the mode's change: %q", ev)
	}
	if ev := srv.alertEvent(httptest.NewRequest("GET", "/", nil), "ex", "input_number.lcards_alert_lab_red_hue"); ev != evAlertLab {
		t.Errorf("a Lab helper's change: %q", ev)
	}
	if ev := srv.alertEvent(httptest.NewRequest("GET", "/", nil), "ex", "sensor.demo_temperature"); ev != "" {
		t.Errorf("another entity's change: %q", ev)
	}

	// Red alert: the page asks for the new colors, takes them, and its
	// charts and sliders draw themselves again.
	setAlertMode(t, srv, "red_alert")
	rr = alertGet(t, srv, "/ex/_/alert", alertGreen)
	body := rr.Body.String()
	if !strings.HasPrefix(body, `<style id="alert-colors">:root {`) || !strings.Contains(body, "--orange: #e61800;") {
		t.Errorf("red alert colors: %.200s", body)
	}
	if m := taken(rr); m != "red_alert" {
		t.Errorf("took %q", m)
	}
	if rr.Header().Get("HX-Trigger") != "dlcars-alert" {
		t.Errorf("HX-Trigger %q", rr.Header().Get("HX-Trigger"))
	}
	if v := srv.alertVarsFor("", "red_alert")["--orange"]; v != "#e61800" {
		t.Errorf("chart colors in red alert: --orange %s", v)
	}

	// Reloaded, it stays in red alert; opened afresh with the auto switch
	// off (LCARdS's default), it keeps the theme's colors.
	mustContain(t, alertGet(t, srv, "/ex/ops", "red_alert").Body.String(), "--orange: #e61800;")
	rr = alertGet(t, srv, "/ex/ops", "")
	mustContain(t, rr.Body.String(), `<style id="alert-colors"></style>`)
	if m := taken(rr); m != alertGreen {
		t.Errorf("opened afresh, took %q", m)
	}
	// The Lab's colors changing leaves such a page as it is.
	if body := alertGet(t, srv, "/ex/_/alert?lab=1", alertGreen).Body.String(); body != normalAnswer {
		t.Errorf("Lab change on a page in normal colors: %s", body)
	}

	// With the auto switch on, a page opened afresh shows the alert.
	srv.src.CallService("input_boolean", "turn_on", nil, map[string]any{"entity_id": alertAutoSwitch})
	rr = alertGet(t, srv, "/ex/ops", "")
	mustContain(t, rr.Body.String(), "--orange: #e61800;")
	if m := taken(rr); m != "red_alert" {
		t.Errorf("auto switch on, took %q", m)
	}

	// Cleared, every page goes back to the theme's colors.
	setAlertMode(t, srv, alertGreen)
	if body := alertGet(t, srv, "/ex/_/alert", "red_alert").Body.String(); body != normalAnswer {
		t.Errorf("cleared: %s", body)
	}
	mustContain(t, alertGet(t, srv, "/ex/ops", "red_alert").Body.String(), `<style id="alert-colors"></style>`)
}

// The Alert Mode Lab's helpers tune the colors, as they tune LCARdS's.
func TestAlertLab(t *testing.T) {
	srv := exampleServer(t)
	setAlertMode(t, srv, "red_alert")
	before := srv.alertVarsFor("", "red_alert")["--orange"]
	srv.src.CallService("input_number", "set_value", map[string]any{"value": 120},
		map[string]any{"entity_id": "input_number.lcards_alert_lab_red_hue"})
	if after := srv.alertVarsFor("", "red_alert")["--orange"]; after == before || after == "" {
		t.Errorf("--orange %s with the Lab's red hue at 120, %s without", after, before)
	}
}

// A site that ignores alerts keeps the theme's colors and doesn't listen.
func TestAlertIgnore(t *testing.T) {
	srv := exampleServer(t)
	srv.SetSite("quiet", "quiet.yaml", &site.Site{Label: "QUIET", Alert: site.AlertIgnore,
		Pages: []site.Page{{Slug: "one", Title: "One", Banner: "QUIET • ONE"}}})
	setAlertMode(t, srv, "red_alert")
	rr := alertGet(t, srv, "/quiet/one", "red_alert")
	if body := rr.Body.String(); strings.Contains(body, "alert-colors") || strings.Contains(body, "sse:alert") {
		t.Error("a site that ignores alerts listens for them")
	}
	if m := taken(rr); m != "" {
		t.Errorf("took %q", m)
	}
	if ev := srv.alertEvent(httptest.NewRequest("GET", "/", nil), "quiet", alertEntity); ev != "" {
		t.Errorf("event %q", ev)
	}
	if v := srv.alertVarsFor("", srv.shownAlert(httptest.NewRequest("GET", "/quiet/_/cells/x", nil), "quiet"))["--orange"]; v != render.ThemeVars("")["--orange"] {
		t.Errorf("chart colors %s", v)
	}
}

// Two controls on one entity (raise and clear an alert, say) both keep up
// with it; each answers into its slot, which the stream may have refreshed
// while its post was on its way.
func TestControlsShareAnEntity(t *testing.T) {
	srv := exampleServer(t)
	st, err := site.Parse("t.yaml", []byte(`title: T
controls:
  red: { name: Red, entity: input_select.lcards_alert_mode, state_classification: { active: [red_alert] }, tap_action: { action: perform-action, perform_action: lcards.red_alert } }
  clear: { name: Clear, entity: input_select.lcards_alert_mode, state_classification: { active: [green_alert] }, tap_action: { action: perform-action, perform_action: lcards.clear_alert } }
pages:
  - { path: a, title: A, quick_actions: [red, clear], columns: [[{ heading: H, type: cells, items: [{ entity: sensor.x }] }]] }
`))
	if err != nil {
		t.Fatal(err)
	}
	srv.SetSite("t", "t.yaml", st)
	ix, _ := srv.siteIndex("t")
	if n := len(ix.controlsByEnt[alertEntity]); n != 2 {
		t.Errorf("%d controls kept up with the entity, want 2", n)
	}
	mustContain(t, get(t, srv.Handler(), "/t/a", nil),
		`<span class="toggle-slot" sse-swap="ctl-red-0"><form hx-post="_/action/red?look=0" hx-target="closest [sse-swap]" hx-swap="innerHTML"`,
		`aria-pressed="false">Red</button>`, `aria-pressed="true">Clear</button>`)
}
