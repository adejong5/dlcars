package server

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/site"
)

const rebuildYAML = `
controls:
  lamp: { name: Lamp, entity: light.bridge }
pages:
  - path: a
    title: A
    quick_actions: [lamp]
    columns: [[{ type: chart, sources: [{ entity: sensor.demo_temperature }] }]]
  - path: b
    title: B
    columns: [[{ type: cells, items: [{ entity: light.bridge, states: { "on": LIT, "off": DARK } }] }]]
`

// A new build of a site reloads only the pages it changed, and keeps the
// drawings of the charts on the others; one that changes what every page
// shows reloads them all.
func TestRebuildChangedPages(t *testing.T) {
	srv := themeServer(t, "", rebuildYAML)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	ctx := context.Background()
	drawings := func() int {
		n := 0
		srv.chartDrawings.mu.Lock()
		defer srv.chartDrawings.mu.Unlock()
		for key := range srv.chartDrawings.kept {
			if strings.HasPrefix(key, "t|a-chart0|") {
				n++
			}
		}
		return n
	}
	ix, _ := srv.siteIndex("t")
	if _, err := srv.drawChart(ctx, "t", "a-chart0", ix.chartByID["a-chart0"], "", 400, 200, 0, time.Minute, "", ""); err != nil {
		t.Fatal(err)
	}
	if drawings() != 1 {
		t.Fatal("no drawing kept")
	}
	a := themeStream(t, ts, "a", srv.pageTheme(ctx, "t", "a"), 10*time.Second)
	b := themeStream(t, ts, "b", srv.pageTheme(ctx, "t", "b"), 10*time.Second)
	time.Sleep(50 * time.Millisecond) // the streams subscribe
	reloads := func(name string, events <-chan string, want bool) {
		t.Helper()
		select {
		case ev := <-events:
			if !want || ev != evReload {
				t.Errorf("page %s: %q", name, ev)
			}
		case <-time.After(300 * time.Millisecond):
			if want {
				t.Errorf("page %s didn't reload", name)
			}
		}
	}
	build := func(yaml string) {
		t.Helper()
		st, err := site.Parse("t.yaml", []byte(yaml))
		if err != nil {
			t.Fatal(err)
		}
		srv.SetSite("t", "t.yaml", st)
	}

	build(strings.Replace(rebuildYAML, "DARK", "UNLIT", 1))
	reloads("b", b, true)
	reloads("a", a, false)
	if drawings() != 1 {
		t.Error("page a's chart drawing was dropped")
	}

	build(strings.Replace(rebuildYAML, "title: B", "title: Bridge", 1))
	reloads("a", a, true)
	reloads("b", b, true)
	if drawings() != 0 {
		t.Error("page a's chart drawing was kept through every page's reload")
	}
}
