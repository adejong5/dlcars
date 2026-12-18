package server

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"
)

const timingYAML = `
pages:
  - slug: a
    title: A
    columns:
      - - type: chart
          chart_type: line
          refresh: "{states.input_text.refresh.state}"
          sources: [{ entity: sensor.demo_temperature }]
        - type: chart
          chart_type: gauge
          refresh: 1s
          sources: [{ entity: input_number.level }]
        - type: chart
          chart_type: gauge
          refresh: 5min
          sources: [{ entity: input_number.other }]
`

// redrawAfter is how long after chart id's drawing the browser asks for it
// again (X-Redraw-After).
func redrawAfter(t *testing.T, srv *Server, id string) string {
	t.Helper()
	return serve(t, srv, httptest.NewRequest("GET", "/t/_/cells/"+id, nil)).Header().Get("X-Redraw-After")
}

// A chart over time is drawn again after its refresh, its template's
// result read at each drawing (a result that isn't a duration keeps the
// last good one, or the default); a pie's, donut's or gauge's timer runs at
// least a minute.
func TestRefreshTimer(t *testing.T) {
	srv := themeServer(t, "", timingYAML)
	setText(srv, "input_text.refresh", "5s")
	if got := redrawAfter(t, srv, "a-chart0"); got != "5" {
		t.Errorf("refresh 5s: drawn again after %q seconds", got)
	}
	setText(srv, "input_text.refresh", "0.5s")
	if got := redrawAfter(t, srv, "a-chart0"); got != "0.5" {
		t.Errorf("refresh 0.5s: drawn again after %q seconds", got)
	}
	setText(srv, "input_text.refresh", "soon")
	if got := redrawAfter(t, srv, "a-chart0"); got != "0.5" {
		t.Errorf("refresh %q: drawn again after %q seconds, want the last good result's", "soon", got)
	}
	// With no good result yet, the default.
	srv = themeServer(t, "", timingYAML)
	setText(srv, "input_text.refresh", "never")
	if got := redrawAfter(t, srv, "a-chart0"); got != "288" {
		t.Errorf("refresh %q: drawn again after %q seconds, want the default", "never", got)
	}
	if got := redrawAfter(t, srv, "a-chart1"); got != "60" {
		t.Errorf("a gauge with refresh 1s: its timer %q seconds, want 60", got)
	}
	if got := redrawAfter(t, srv, "a-chart2"); got != "300" {
		t.Errorf("a gauge with refresh 5min: its timer %q seconds, want 300", got)
	}
}

// A gauge told to redraw is told again no sooner than its refresh: a
// change within it is held, and told once it has passed, on a multiple of
// the refresh on the clock.
func TestRefreshGap(t *testing.T) {
	srv := themeServer(t, "", timingYAML)
	setNumber := func(id string, v float64) {
		srv.src.CallService("input_number", "set_value", map[string]any{"value": v}, map[string]any{"entity_id": id})
	}
	setNumber("input_number.level", 1)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	events := themeStream(t, ts, "a", srv.pageTheme(context.Background(), "t", "a"), 10*time.Second)
	time.Sleep(50 * time.Millisecond) // the stream subscribes
	next := func(within time.Duration) (string, time.Duration) {
		start := time.Now()
		select {
		case ev := <-events:
			return ev, time.Since(start)
		case <-time.After(within):
			return "", within
		}
	}
	setNumber("input_number.level", 2)
	if ev, _ := next(time.Second); ev != "a-chart1" {
		t.Fatalf("the first change: %q", ev)
	}
	told := time.Now()
	setNumber("input_number.level", 3)
	setNumber("input_number.level", 4)
	if ev, _ := next(500 * time.Millisecond); ev != "" {
		t.Fatalf("told %q within the refresh", ev)
	}
	if ev, _ := next(2 * time.Second); ev != "a-chart1" {
		t.Fatalf("the held change: %q", ev)
	}
	// Told on a whole second of the clock, with every other console.
	if at := time.Now(); at.Sub(at.Truncate(time.Second)) > 300*time.Millisecond {
		t.Errorf("the held change told at %v, not on the refresh's multiple", at.Format("15:04:05.000"))
	}
	if d := time.Since(told); d < 900*time.Millisecond {
		t.Errorf("told again after %v, within the refresh", d)
	}
	if ev, _ := next(1500 * time.Millisecond); ev != "" {
		t.Errorf("told again: %q", ev)
	}
}

// TestRefreshGapOnClock: a change that comes once the refresh has passed,
// but before the multiple a held change waits for, waits for it too, and
// the console is told once.
func TestRefreshGapOnClock(t *testing.T) {
	srv := themeServer(t, "", timingYAML)
	setNumber := func(id string, v float64) {
		srv.src.CallService("input_number", "set_value", map[string]any{"value": v}, map[string]any{"entity_id": id})
	}
	setNumber("input_number.level", 1)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	events := themeStream(t, ts, "a", srv.pageTheme(context.Background(), "t", "a"), 10*time.Second)
	time.Sleep(50 * time.Millisecond) // the stream subscribes
	next := func(within time.Duration) string {
		select {
		case ev := <-events:
			return ev
		case <-time.After(within):
			return ""
		}
	}
	// The first change a tenth past a second: its refresh passes a tenth
	// past the next, and the held change waits for the one after.
	now := time.Now()
	time.Sleep(now.Truncate(time.Second).Add(1100 * time.Millisecond).Sub(now))
	setNumber("input_number.level", 2)
	if ev := next(time.Second); ev != "a-chart1" {
		t.Fatalf("the first change: %q", ev)
	}
	told := time.Now()
	setNumber("input_number.level", 3) // held
	time.Sleep(time.Until(told.Add(1250 * time.Millisecond)))
	setNumber("input_number.level", 4) // past the refresh, before the multiple
	if ev := next(400 * time.Millisecond); ev != "" {
		t.Fatalf("told %q before the multiple", ev)
	}
	if ev := next(time.Second); ev != "a-chart1" {
		t.Fatalf("the held change: %q", ev)
	}
	if at := time.Now(); at.Sub(at.Truncate(time.Second)) > 300*time.Millisecond {
		t.Errorf("the held change told at %v, not on the refresh's multiple", at.Format("15:04:05.000"))
	}
	if ev := next(1500 * time.Millisecond); ev != "" {
		t.Errorf("told again: %q", ev)
	}
}
