package server

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// structureServer serves site t from yaml, with structural templates, its
// builds' gap shortened to gap.
func structureServer(t *testing.T, yaml string, gap time.Duration, texts map[string]string) *Server {
	t.Helper()
	st, err := site.Parse("t.yaml", []byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	if st.Structure == nil {
		t.Fatal("the site has no structural templates")
	}
	srv := exampleServerWith(t, config.Config{})
	srv.themes.gap = gap
	for id, v := range texts {
		setText(srv, "input_text."+id, v)
	}
	srv.SetSite("t", "t.yaml", st)
	t.Cleanup(func() { srv.stopStructure("t") })
	return srv
}

// waitSite waits for site t to have page slug, or for its errors to
// contain want when slug is "".
func waitSite(t *testing.T, srv *Server, slug, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		ix, _ := srv.siteIndex("t")
		var errs []string
		for _, st := range srv.siteList() {
			if st.Name == "t" {
				errs = st.Errors
			}
		}
		if _, ok := ix.pageBySlug[slug]; ok && slug != "" || slug == "" && strings.Contains(strings.Join(errs, "\n"), want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waiting for page %q or %q: errors %v", slug, want, errs)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

const structureYAML = `
pages:
  - path: "{states.input_text.slug.state}"
    title: Deck
    columns:
      - - type: "{states.input_text.kind.state}"
          items: [{ entity: sensor.demo_temperature }]
`

// A site is built from its structural templates' results, and built again
// when one changes, at most once a gap; a result that makes a site the
// file couldn't be keeps the last good build, and the Core says why.
func TestStructuralSite(t *testing.T) {
	const gap = 300 * time.Millisecond
	srv := structureServer(t, structureYAML, gap, map[string]string{"slug": "bridge", "kind": "cells"})
	waitSite(t, srv, "bridge", "")
	built := time.Now()
	body := serve(t, srv, httptest.NewRequest("GET", "/t/bridge", nil)).Body.String()
	mustContain(t, body, `class="dash-sec"`)

	setText(srv, "input_text.slug", "ops")
	waitSite(t, srv, "ops", "")
	if d := time.Since(built); d < gap-50*time.Millisecond {
		t.Errorf("built again after %v, want the gap, %v", d, gap)
	}

	setText(srv, "input_text.kind", "dials")
	waitSite(t, srv, "", `t.yaml:6: section type "dials"`)
	if ix, _ := srv.siteIndex("t"); ix.pageBySlug["ops"].Slug != "ops" {
		t.Error("a bad build replaced the last good one")
	}
}

// Until its structural templates have results, a site has no pages: a
// page asked for waits a moment, and the Core says what the site waits
// for.
func TestStructuralWaits(t *testing.T) {
	srv := structureServer(t, structureYAML, time.Second, nil)
	// The mock gives every template a result at once: the site's watcher
	// is held back, so none comes.
	srv.stopStructure("t")
	srv.structs.mu.Lock()
	ss := &structSite{stop: make(chan struct{}), tried: make(chan struct{})}
	srv.structs.sites["t"] = ss
	srv.structs.mu.Unlock()
	time.AfterFunc(firstResults, ss.settle)
	start := time.Now()
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/t/bridge", nil))
	if code := rec.Code; code != 404 {
		t.Errorf("a page of a site not built yet: %d", code)
	}
	if d := time.Since(start); d < firstResults-100*time.Millisecond {
		t.Errorf("answered after %v, want it to wait %v", d, firstResults)
	}
	waitSite(t, srv, "", "waiting for the results of its structural templates (line 3, 6)")
	// A moment after the load, nothing waits.
	start = time.Now()
	srv.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/t/bridge", nil))
	if d := time.Since(start); d > firstResults/2 {
		t.Errorf("a later page answered after %v", d)
	}
}

// A structural template that fails ends the wait, and the Core says why.
func TestStructuralTemplateFails(t *testing.T) {
	srv := structureServer(t, strings.Replace(structureYAML, `"{states.input_text.kind.state}"`, `"[[[ throw new Error('broken') ]]]"`, 1), time.Second, map[string]string{"slug": "bridge"})
	waitSite(t, srv, "", "t.yaml:6: the structural template failed")
	start := time.Now()
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/t/bridge", nil))
	if d := time.Since(start); rec.Code != 404 || d > firstResults/2 {
		t.Errorf("answered %d after %v", rec.Code, d)
	}
}

// A JavaScript template may give a whole list of items, as JSON. (The
// mock makes states up only when asked for, so the list is of states
// set.)
func TestStructuralList(t *testing.T) {
	srv := structureServer(t, `
pages:
  - path: deck
    title: Deck
    columns:
      - - type: cells
          items: "[[[ return JSON.stringify(Object.keys(states).filter(id => id.startsWith('input_text.deck_')).sort().map(id => ({ entity: id }))) ]]]"
`, time.Second, map[string]string{"deck_a": "1", "deck_b": "2"})
	waitSite(t, srv, "deck", "")
	ix, _ := srv.siteIndex("t")
	elems := ix.pageBySlug["deck"].Cols[0][0].Elems
	if len(elems) != 2 || elems[0].Entity != "input_text.deck_a" || elems[1].Entity != "input_text.deck_b" {
		t.Fatalf("items %+v", elems)
	}
}

// While a structural site's file loads again, the site last built keeps
// its templates running, and their results.
func TestStructuralReloadKeepsTemplates(t *testing.T) {
	yaml := strings.Replace(structureYAML, "title: Deck", "title: \"{states.input_text.title.state}\"", 1)
	srv := structureServer(t, yaml, time.Second, map[string]string{"slug": "bridge", "kind": "cells", "title": "Main"})
	waitSite(t, srv, "bridge", "")
	ix, _ := srv.siteIndex("t")
	ts := siteTemplates(ix.site)
	if len(ts) == 0 {
		t.Fatal("the built site has no templates")
	}
	id := tpl.ID(ts[0])
	srv.tpl.Settle()
	if _, ok := srv.src.State(id); !ok {
		t.Fatal("the title template has no result")
	}
	st, err := site.Parse("t.yaml", []byte(yaml))
	if err != nil {
		t.Fatal(err)
	}
	srv.SetSite("t", "t.yaml", st)
	srv.tpl.Settle()
	if _, ok := srv.src.State(id); !ok {
		t.Error("loading the file again dropped the built site's template")
	}
}

// While its file's structural templates give no good build, a site keeps
// serving its last build without making its pages wait.
func TestStructuralNoWaitWhenServing(t *testing.T) {
	srv := structureServer(t, structureYAML, time.Second, map[string]string{"slug": "bridge", "kind": "cells"})
	waitSite(t, srv, "bridge", "")
	setText(srv, "input_text.kind", "dials")
	st, err := site.Parse("t.yaml", []byte(structureYAML))
	if err != nil {
		t.Fatal(err)
	}
	srv.SetSite("t", "t.yaml", st)
	waitSite(t, srv, "", `section type "dials"`)
	start := time.Now()
	body := serve(t, srv, httptest.NewRequest("GET", "/t/bridge", nil)).Body.String()
	mustContain(t, body, `class="dash-sec"`)
	if d := time.Since(start); d > firstResults/2 {
		t.Errorf("the last good build answered after %v", d)
	}
}

// A site whose first build fails makes no page wait for it.
func TestStructuralNoWaitWhenFailed(t *testing.T) {
	srv := structureServer(t, structureYAML, time.Second, map[string]string{"slug": "bridge", "kind": "dials"})
	waitSite(t, srv, "", `section type "dials"`)
	start := time.Now()
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/t/bridge", nil))
	if rec.Code != 404 {
		t.Errorf("a page of a site not built: %d", rec.Code)
	}
	if d := time.Since(start); d > firstResults/2 {
		t.Errorf("answered after %v", d)
	}
}
