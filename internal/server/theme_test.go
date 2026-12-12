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
	if got, _ := srv.nextTheme(context.Background(), "t", "b", "nemesis-blue"); got != "lower-decks-padd" {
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

// Requests that come while a template runs wait for its result rather than
// run it again, and the next run comes with a change of its states.
func TestThemeTemplateShared(t *testing.T) {
	tmpl := "[[[ var t = Date.now(); while (Date.now() - t < 100) {} return states['input_select.lcars_theme'].state ]]]"
	srv := themeServer(t, "", themePages(`"`+tmpl+`"`, ""))
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			if got := srv.pageTheme(context.Background(), "t", "a"); got != "nemesis-blue" {
				t.Errorf("got %q, want nemesis-blue", got)
			}
		})
	}
	wg.Wait()
	if n := srv.themes.made.Load(); n != 1 {
		t.Errorf("%d runs for 10 requests, want 1", n)
	}
	setTheme(srv, "input_select.lcars_theme", "lower-decks")
	if got := srv.pageTheme(context.Background(), "t", "b"); got != "lower-decks" {
		t.Errorf("after the change: %q", got)
	}
	if n := srv.themes.made.Load(); n != 2 {
		t.Errorf("%d runs after the change, want 2", n)
	}
	// A request that goes while it waits gives up its wait.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	ix, _ := srv.siteIndex("t")
	if _, err := srv.runThemeTemplate(ctx, "t", ix.site.Theme); err == nil {
		t.Error("a request that has gone: no error")
	}
	if got := srv.pageTheme(context.Background(), "t", "a"); got != "nemesis-blue" {
		t.Errorf("after a request gave up: %q", got)
	}
}

// A template that runs past its time limit isn't run again for themeRest,
// whatever its states do: its pages have the default meanwhile.
func TestThemeTemplateRest(t *testing.T) {
	tmpl := "[[[ var s = states['input_select.lcars_theme'].state; if (s === 'spin') { while (true) {} } return s ]]]"
	srv := themeServer(t, "lower-decks", themePages(`"`+tmpl+`"`, ""))
	setTheme(srv, "input_select.lcars_theme", "spin")
	if got := srv.pageTheme(context.Background(), "t", "a"); got != "lower-decks" {
		t.Errorf("past its time limit: %q, want the default", got)
	}
	setTheme(srv, "input_select.lcars_theme", "nemesis-blue")
	if got := srv.pageTheme(context.Background(), "t", "a"); got != "lower-decks" {
		t.Errorf("resting: %q, want the default", got)
	}
	if n := srv.themes.made.Load(); n != 1 {
		t.Errorf("%d runs while it rests, want 1", n)
	}
	srv.themes.mu.Lock()
	for _, r := range srv.themes.runs {
		r.ended = time.Now().Add(-themeRest)
	}
	srv.themes.mu.Unlock()
	if got := srv.pageTheme(context.Background(), "t", "a"); got != "nemesis-blue" {
		t.Errorf("rested: %q, want nemesis-blue", got)
	}
	// The site's reload forgets it.
	ix, _ := srv.siteIndex("t")
	srv.SetSite("t", "t.yaml", ix.site)
	srv.themes.mu.Lock()
	n := len(srv.themes.runs)
	srv.themes.mu.Unlock()
	if n != 0 {
		t.Errorf("%d runs kept after the site's reload", n)
	}
}
