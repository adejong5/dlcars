package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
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

// setTheme sets an input_select, and runs the templates it changes.
func setTheme(srv *Server, id, v string) {
	srv.src.CallService("input_select", "select_option", map[string]any{"option": v}, map[string]any{"entity_id": id})
	srv.tpl.Settle()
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
// asks. One that names no theme leaves the page the theme it had, and a
// template that returns nothing gives the default.
func TestFollowedTheme(t *testing.T) {
	srv := themeServer(t, "lower-decks", themePages("{ entity: input_select.lcars_theme }",
		`"[[[ var s = states['input_select.lcars_theme'].state; return s === 'nemesis-blue' ? 'ha-lcars-modern' : s === 'unavailable' ? 'nope' : null ]]]"`))
	for _, tc := range []struct{ state, a, b string }{
		{"nemesis-blue", "nemesis-blue", "ha-lcars-modern"},
		{"Lower-Decks-PADD", "lower-decks-padd", "lower-decks"},
		{"unavailable", "lower-decks-padd", "lower-decks"},
		{"classic", "", "lower-decks"}, // the base theme's one name
	} {
		setTheme(srv, "input_select.lcars_theme", tc.state)
		if got := srv.pageTheme(context.Background(), "t", "a"); got != tc.a {
			t.Errorf("%s: page a: %q, want %q", tc.state, got, tc.a)
		}
		if got := srv.pageTheme(context.Background(), "t", "b"); got != tc.b {
			t.Errorf("%s: page b: %q, want %q", tc.state, got, tc.b)
		}
	}

	// One that names no theme before it has named one gives the default:
	// a template that fails, too, and one that returns nothing.
	for _, tmpl := range []string{"[[[ return states['sensor.none'].state ]]]", "[[[ while (true) {} ]]]", "[[[ return null ]]]"} {
		srv := themeServer(t, "lower-decks", themePages(`"`+tmpl+`"`, ""))
		if got := srv.pageTheme(context.Background(), "t", "a"); got != "lower-decks" {
			t.Errorf("%s: %q, want the default", tmpl, got)
		}
	}
	// A page the site doesn't have takes the site's theme (classic, the
	// entity's last state); a site that isn't there, the default.
	if got := srv.pageTheme(context.Background(), "t", "nope"); got != "" {
		t.Errorf("an unknown page: %q", got)
	}
	if got := srv.pageTheme(context.Background(), "nope", "a"); got != "lower-decks" {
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
	if got := srv.alertVarsFor(srv.pageTheme(context.Background(), "t", sliderPage("b-slider0")), alertGreen)["--elbow-upper"]; got != blue["--elbow-upper"] {
		t.Errorf("page b's slider: --elbow-upper %q, want %q", got, blue["--elbow-upper"])
	}
	if got := srv.alertVarsFor(srv.pageTheme(context.Background(), "t", chartPage("a-chart0")), alertGreen)["--elbow-upper"]; got != classic["--elbow-upper"] {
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

// themeWarnings are the Core's warnings for site t.
func themeWarnings(srv *Server) []string {
	srv.mu.Lock()
	defer srv.mu.Unlock()
	return srv.sites["t"].status.Warnings
}

// A followed theme that names no theme shows in the Core, with its line,
// until it names one again; the site's reload clears it.
func TestThemeProblems(t *testing.T) {
	srv := themeServer(t, "", themePages("{ entity: input_select.lcars_theme }",
		`"[[[ return states['input_select.lcars_theme'].state === 'unavailable' ? 'nope' : 'lower-decks' ]]]"`))
	setTheme(srv, "input_select.lcars_theme", "unavailable")
	srv.pageTheme(context.Background(), "t", "a")
	srv.pageTheme(context.Background(), "t", "b")
	srv.pageTheme(context.Background(), "t", "a") // once
	w := themeWarnings(srv)
	if len(w) != 2 ||
		!strings.HasPrefix(w[0], `t.yaml:1: theme: input_select.lcars_theme is "unavailable", not a theme's name: its pages keep the theme they have`) ||
		!strings.HasPrefix(w[1], `t.yaml:8: theme: the template gave "nope", not a theme's name`) {
		t.Fatalf("the Core's warnings: %q", w)
	}
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	srv.pageTheme(context.Background(), "t", "a")
	if w := themeWarnings(srv); len(w) != 1 || !strings.Contains(w[0], "template") {
		t.Errorf("after the entity names a theme: %q", w)
	}
	ix, _ := srv.siteIndex("t")
	srv.SetSite("t", "t.yaml", ix.site)
	if w := themeWarnings(srv); len(w) != 0 {
		t.Errorf("after the site's reload: %q", w)
	}
}

// themeStream opens the stream of site t's page, drawn under theme, and
// gives the names of its events as they come, for d or until the test
// ends. Close ts with t.Cleanup.
func themeStream(t *testing.T, ts *httptest.Server, page, theme string, d time.Duration) <-chan string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel) // before the server's Close, which waits for it
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse?boot="+render.BootID()+"&page="+page+"&theme="+theme, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // ": connected"
	events := make(chan string, 16)
	go func() {
		defer cancel()
		defer resp.Body.Close()
		defer close(events)
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return
			}
			if ev, ok := strings.CutPrefix(strings.TrimSpace(line), "event: "); ok {
				events <- ev
			}
		}
	}()
	return events
}

// A page's stream reloads it when its theme comes to be another: at once
// if it changed before the stream opened, else when the entity changes.
func TestThemeReload(t *testing.T) {
	srv := themeServer(t, "", themePages("", "{ entity: input_select.lcars_theme }"))
	srv.themes.gap = 0
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	if ev := <-themeStream(t, ts, "b", "classic", 3*time.Second); ev != evReload {
		t.Errorf("drawn under another theme: %q, want a reload", ev)
	}
	c := themeStream(t, ts, "b", "nemesis-blue", 3*time.Second)
	setTheme(srv, "input_select.lcars_theme", "lower-decks")
	if ev := <-c; ev != evReload {
		t.Errorf("the entity changed: %q, want a reload", ev)
	}
	// A state that names no theme, such as unavailable, leaves the page as
	// it is: the light's change comes first, and the next theme reloads it.
	c = themeStream(t, ts, "b", "lower-decks", 3*time.Second)
	setTheme(srv, "input_select.lcars_theme", "unavailable")
	srv.src.CallService("light", "toggle", nil, map[string]any{"entity_id": "light.bridge"})
	if ev := <-c; ev == evReload {
		t.Error("unavailable reloads the page")
	}
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	for ev := range c {
		if ev == evReload {
			break
		}
	}
	// classic and the default "" are the same theme.
	setTheme(srv, "input_select.lcars_theme", "classic")
	c = themeStream(t, ts, "b", "", 3*time.Second)
	srv.src.CallService("light", "toggle", nil, map[string]any{"entity_id": "light.bridge"})
	if ev := <-c; ev == evReload {
		t.Error("classic reloads a page drawn under the default classic")
	}
	// Page a's theme doesn't follow it: the light's change comes first.
	c = themeStream(t, ts, "a", "", 3*time.Second)
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	srv.src.CallService("light", "toggle", nil, map[string]any{"entity_id": "light.bridge"})
	if ev := <-c; ev == evReload {
		t.Error("page a reloads for page b's theme")
	}
}

// A theme template that builds an id follows the entity it names now: a
// change to it reloads the page, through the template's result, and a
// change to the one it named before doesn't.
func TestThemeBuiltID(t *testing.T) {
	srv := themeServer(t, "", themePages("", `"[[[ return states['input_select.' + states['input_select.shift'].state + '_theme'].state ]]]"`))
	setTheme(srv, "input_select.night_theme", "nemesis-blue")
	setTheme(srv, "input_select.day_theme", "lower-decks")
	setTheme(srv, "input_select.shift", "night")
	ix, _ := srv.siteIndex("t")
	srv.SetSite("t", "t.yaml", ix.site)
	waitTheme(t, srv, "b", "nemesis-blue")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	c := themeStream(t, ts, "b", "nemesis-blue", 3*time.Second)
	setTheme(srv, "input_select.night_theme", "ha-lcars-modern")
	if ev := <-c; ev != evReload {
		t.Errorf("the entity it builds the id of changed: %q, want a reload", ev)
	}
	setTheme(srv, "input_select.shift", "day")
	if got := srv.pageTheme(context.Background(), "t", "b"); got != "lower-decks" {
		t.Errorf("after the shift changed: %q, want lower-decks", got)
	}
	// The night theme no longer counts: the light's change comes first.
	c = themeStream(t, ts, "b", "lower-decks", 3*time.Second)
	setTheme(srv, "input_select.night_theme", "nemesis-blue")
	srv.src.CallService("light", "toggle", nil, map[string]any{"entity_id": "light.bridge"})
	if ev := <-c; ev == evReload {
		t.Error("the entity it named before reloads the page")
	}
}

// A theme read through a variable that is a template follows the
// variable's result: a change of what it reads reloads the page.
func TestThemeVariables(t *testing.T) {
	srv := themeServer(t, "", `variables:
  accent: blue
  shift: "{states.input_select.shift.state}"
theme: "[[[ return variables.shift === 'night' ? 'nemesis-' + variables.accent : 'lower-decks' ]]]"
pages:
  - slug: a
    title: A
    columns: [[{ type: cells, items: [{ entity: light.bridge }] }]]
`)
	setTheme(srv, "input_select.shift", "night")
	waitTheme(t, srv, "a", "nemesis-blue")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	c := themeStream(t, ts, "a", "nemesis-blue", 3*time.Second)
	setTheme(srv, "input_select.shift", "day")
	if ev := <-c; ev != evReload {
		t.Errorf("the variable's entity changed: %q, want a reload", ev)
	}
	if got := srv.pageTheme(context.Background(), "t", "a"); got != "lower-decks" {
		t.Errorf("after the change: %q", got)
	}
}

// A page reloads into another theme at most once a gap: a change within it
// reloads the page when the gap ends, into the theme of then, and a change
// back to the page's theme within it doesn't reload it.
func TestThemeReloadGap(t *testing.T) {
	const gap = 400 * time.Millisecond
	srv := themeServer(t, "", themePages("", "{ entity: input_select.lcars_theme }"))
	srv.themes.gap = gap
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	start := time.Now()
	if ev := <-themeStream(t, ts, "b", "classic", 3*time.Second); ev != evReload {
		t.Fatalf("drawn under another theme: %q, want a reload", ev)
	}
	// A second console on the page, drawn under the old theme too,
	// reloads with the first.
	if ev := <-themeStream(t, ts, "b", "classic", 3*time.Second); ev != evReload {
		t.Errorf("the page's other console: %q, want a reload", ev)
	}
	c := themeStream(t, ts, "b", "nemesis-blue", 3*time.Second)
	setTheme(srv, "input_select.lcars_theme", "lower-decks")
	setTheme(srv, "input_select.lcars_theme", "lower-decks-padd")
	if ev := <-c; ev != evReload {
		t.Errorf("the entity changed: %q, want a reload", ev)
	}
	if d := time.Since(start); d < gap {
		t.Errorf("reloaded again after %v, want %v or more", d, gap)
	}
	if got, _, _ := srv.nextPage(context.Background(), "t", "b", "nemesis-blue", ""); got != "lower-decks-padd" {
		t.Errorf("it reloaded into %q, want the theme of the gap's end", got)
	}

	// Back to the page's theme within the gap: no reload.
	c = themeStream(t, ts, "b", "lower-decks-padd", 2*gap)
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	setTheme(srv, "input_select.lcars_theme", "lower-decks-padd")
	for ev := range c {
		if ev == evReload {
			t.Error("reloaded into the theme it has")
		}
	}
}

// Requests for a page whose theme is a template wait for its first result
// and share it: the template runs once, and again when what it reads
// changes.
func TestThemeTemplateOnce(t *testing.T) {
	tmpl := "[[[ var t = Date.now(); while (Date.now() - t < 100) {} return states['input_select.lcars_theme'].state ]]]"
	srv := themeServer(t, "", themePages(`"`+tmpl+`"`, ""))
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	ix, _ := srv.siteIndex("t")
	srv.SetSite("t", "t.yaml", ix.site) // runs it on the state set
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if got := srv.pageTheme(context.Background(), "t", "a"); got != "nemesis-blue" {
				t.Errorf("got %q, want nemesis-blue", got)
			}
		})
	}
	wg.Wait()
	runs := srv.tpl.Runs()
	setTheme(srv, "input_select.lcars_theme", "lower-decks")
	waitTheme(t, srv, "b", "lower-decks")
	if n := srv.tpl.Runs() - runs; n < 1 || n > 2 {
		t.Errorf("%d runs after the change, want 1 (2 with the clock's minute)", n)
	}
	// A request that has gone doesn't wait.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if got := srv.pageTheme(ctx, "t", "a"); got != "" {
		t.Errorf("a request that has gone: %q, want the default", got)
	}
}

// A template that runs past its time limit leaves its pages the theme they
// had, and says so in the Core.
func TestThemeTemplateTimeout(t *testing.T) {
	tmpl := "[[[ var s = states['input_select.lcars_theme'].state; if (s === 'spin') { while (true) {} } return s ]]]"
	srv := themeServer(t, "lower-decks", themePages(`"`+tmpl+`"`, ""))
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	waitTheme(t, srv, "a", "nemesis-blue")
	setTheme(srv, "input_select.lcars_theme", "spin")
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(strings.Join(themeWarnings(srv), "\n"), "time limit") {
		if time.Now().After(deadline) {
			t.Fatalf("no time-limit warning: %q", themeWarnings(srv))
		}
		srv.pageTheme(context.Background(), "t", "a")
		time.Sleep(20 * time.Millisecond)
	}
	if got := srv.pageTheme(context.Background(), "t", "a"); got != "nemesis-blue" {
		t.Errorf("past its time limit: %q, want the theme it had", got)
	}
}

// waitTheme waits for a page's theme to be want.
func waitTheme(t *testing.T, srv *Server, page, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := srv.pageTheme(context.Background(), "t", page)
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("page %s: theme %q, want %q", page, got, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
