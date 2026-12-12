package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

// themeServer serves a site, "t", from yaml, with the server's default
// theme def.
func themeServer(t *testing.T, def, yaml string) *Server {
	t.Helper()
	st, err := site.Parse("t.yaml", []byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServerWith(t, config.Config{Theme: def})
	srv.SetSite("t", "t.yaml", st)
	return srv
}

// themePages is a site with theme (a setting line, or "") and two pages,
// the second with pageTheme ("" for none).
func themePages(theme, pageTheme string) string {
	s := ""
	if theme != "" {
		s += "theme: " + theme + "\n"
	}
	s += "pages:\n  - slug: a\n    title: A\n    columns: [[{ type: cells, items: [{ entity: light.bridge }] }]]\n  - slug: b\n    title: B\n"
	if pageTheme != "" {
		s += "    theme: " + pageTheme + "\n"
	}
	return s + "    columns: [[{ type: cells, items: [{ entity: light.bridge }] }]]\n"
}

func setTheme(srv *Server, id, v string) {
	srv.src.CallService("input_select", "select_option", map[string]any{"option": v}, map[string]any{"entity_id": id})
}

// A page loads its theme's stylesheet: its own, its site's, or the
// server's default; the Core keeps the default.
func TestPageTheme(t *testing.T) {
	sheet := func(theme string) string { return "/theme-" + theme + `.css"` }
	srv := themeServer(t, "lower-decks", themePages("nemesis-blue", "ha-lcars-modern"))
	h := srv.Handler()
	a, b := get(t, h, "/t/a", nil), get(t, h, "/t/b", nil)
	mustContain(t, a, sheet("nemesis-blue"), `&amp;theme=nemesis-blue"`)
	mustContain(t, b, sheet("ha-lcars-modern"), `/ha-lcars.css"`, `&amp;theme=ha-lcars-modern"`)
	for _, page := range []string{a, b} {
		if strings.Contains(page, sheet("lower-decks")) {
			t.Error("a page with a theme loads the default's too")
		}
	}
	mustContain(t, get(t, h, "/", nil), sheet("lower-decks"))

	// No theme: the default; a page's classic: the base alone.
	srv = themeServer(t, "lower-decks", themePages("", "classic"))
	mustContain(t, get(t, srv.Handler(), "/t/a", nil), sheet("lower-decks"))
	if b := get(t, srv.Handler(), "/t/b", nil); strings.Contains(b, "theme-") {
		t.Error("a classic page loads a theme's stylesheet")
	}
}

// A theme that follows an entity or a template is worked out when a page
// asks; one that names no theme gives the default.
func TestFollowedTheme(t *testing.T) {
	srv := themeServer(t, "lower-decks", themePages("{ entity: input_select.lcars_theme }",
		`"[[[ return states['input_select.lcars_theme'].state === 'nemesis-blue' ? 'ha-lcars-modern' : 'nope' ]]]"`))
	for _, tc := range []struct{ state, a, b string }{
		{"nemesis-blue", "nemesis-blue", "ha-lcars-modern"},
		{"Lower-Decks-PADD", "lower-decks-padd", "lower-decks"},
		{"unavailable", "lower-decks", "lower-decks"},
	} {
		setTheme(srv, "input_select.lcars_theme", tc.state)
		if got := srv.pageTheme("t", "a"); got != tc.a {
			t.Errorf("%s: page a: %q, want %q", tc.state, got, tc.a)
		}
		if got := srv.pageTheme("t", "b"); got != tc.b {
			t.Errorf("%s: page b: %q, want %q", tc.state, got, tc.b)
		}
	}

	// A template that fails gives the default, and so does one that
	// returns nothing.
	for _, tmpl := range []string{"[[[ return states['sensor.none'].state ]]]", "[[[ while (true) {} ]]]", "[[[ return null ]]]"} {
		srv := themeServer(t, "lower-decks", themePages(`"`+tmpl+`"`, ""))
		if got := srv.pageTheme("t", "a"); got != "lower-decks" {
			t.Errorf("%s: %q, want the default", tmpl, got)
		}
	}
	// A page or site that isn't there has the default.
	if got := srv.pageTheme("t", "nope"); got != "lower-decks" {
		t.Errorf("an unknown page: %q", got)
	}
	if got := srv.pageTheme("nope", "a"); got != "lower-decks" {
		t.Errorf("an unknown site: %q", got)
	}
}

// Charts and sliders take their page's theme's colors, in an alert too,
// and a chart's drawings for different themes are kept apart.
func TestDrawingsTheme(t *testing.T) {
	classic, blue := render.ThemeVars(""), render.ThemeVars("nemesis-blue")
	if classic["--elbow-upper"] == blue["--elbow-upper"] {
		t.Fatal("the themes' --elbow-upper are the same: pick another variable")
	}
	srv := themeServer(t, "", themePages("", "nemesis-blue"))
	if got := srv.alertVarsFor(srv.pageTheme("t", sliderPage("b-slider0")), alertGreen)["--elbow-upper"]; got != blue["--elbow-upper"] {
		t.Errorf("page b's slider: --elbow-upper %q, want %q", got, blue["--elbow-upper"])
	}
	if got := srv.alertVarsFor(srv.pageTheme("t", chartPage("a-chart0")), alertGreen)["--elbow-upper"]; got != classic["--elbow-upper"] {
		t.Errorf("page a's chart: --elbow-upper %q, want %q", got, classic["--elbow-upper"])
	}
	red, blueRed := srv.alertVarsFor("", "red_alert"), srv.alertVarsFor("nemesis-blue", "red_alert")
	if red["--elbow-upper"] == classic["--elbow-upper"] || blueRed["--elbow-upper"] == blue["--elbow-upper"] {
		t.Error("a red alert doesn't recolor --elbow-upper")
	}
	if got := srv.alertCSS("nemesis-blue", "red_alert"); !strings.Contains(string(got), blueRed["--elbow-upper"]) {
		t.Errorf("the alert stylesheet for nemesis-blue: %s", got)
	}
}

// A page's stream reloads it when its theme comes to be another: at once
// if it changed before the stream opened, else when the entity changes.
func TestThemeReload(t *testing.T) {
	srv := themeServer(t, "", themePages("", "{ entity: input_select.lcars_theme }"))
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// first is the stream's first event, after change, for page drawn under
	// theme.
	first := func(page, theme string, change func()) string {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse?boot="+render.BootID()+"&page="+page+"&theme="+theme, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		rd := bufio.NewReader(resp.Body)
		rd.ReadString('\n') // ": connected"
		change()
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return ""
			}
			if ev, ok := strings.CutPrefix(strings.TrimSpace(line), "event: "); ok {
				return ev
			}
		}
	}
	none := func() {}
	if ev := first("b", "classic", none); ev != evReload {
		t.Errorf("drawn under another theme: %q, want a reload", ev)
	}
	if ev := first("b", "nemesis-blue", func() { setTheme(srv, "input_select.lcars_theme", "lower-decks") }); ev != evReload {
		t.Errorf("the entity changed: %q, want a reload", ev)
	}
	// Page a's theme doesn't follow it: the light's change comes first.
	if ev := first("a", "", func() {
		setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
		srv.src.CallService("light", "toggle", nil, map[string]any{"entity_id": "light.bridge"})
	}); ev == evReload {
		t.Error("page a reloads for page b's theme")
	}
}
