package server

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/echarts"
)

// The chart drawings kept are bounded: stale ones go when another is kept,
// and past chartsKept the oldest, whatever sizes a console asks for.
func TestChartsKept(t *testing.T) {
	s := &Server{drawn: map[string]drawnChart{}}
	now := time.Now()
	s.keepChart("stale", drawnChart{at: now.Add(-time.Minute), until: now.Add(-time.Second)}, now)
	s.keepChart("fresh", drawnChart{at: now, until: now.Add(time.Minute)}, now)
	if _, ok := s.drawn["stale"]; ok {
		t.Error("a stale drawing was kept")
	}
	for i := range 2 * chartsKept {
		at := now.Add(time.Duration(i+1) * time.Millisecond)
		s.keepChart(fmt.Sprint("size", i), drawnChart{at: at, until: now.Add(time.Minute)}, now)
	}
	if len(s.drawn) != chartsKept {
		t.Errorf("%d drawings kept, want %d", len(s.drawn), chartsKept)
	}
	if _, ok := s.drawn["fresh"]; ok {
		t.Error("the oldest drawing was kept past the bound")
	}
	if _, ok := s.drawn[fmt.Sprint("size", 2*chartsKept-1)]; !ok {
		t.Error("the newest drawing was dropped")
	}
}

// A source bringing more readings than maxChartRows is refused before the
// engine spends its time on it, naming the entity.
func TestCheckReadings(t *testing.T) {
	sp := &chart.Spec{Type: chart.Heatmap, Series: []chart.Series{{Entity: "sensor.a"}, {Entity: "sensor.b"}}}
	req := echarts.Request{Rows: []any{make([]echarts.Row, 10), make([]echarts.Row, maxChartRows+1)}}
	var many tooManyReadings
	if err := checkReadings(sp, req); !errors.As(err, &many) || many.entity != "sensor.b" || many.n != maxChartRows+1 {
		t.Errorf("err %v", err)
	}
	req.Rows[1] = make([]echarts.Row, maxChartRows)
	if err := checkReadings(sp, req); err != nil {
		t.Errorf("at the limit: %v", err)
	}
}

// Requests for a chart at the same size while it is being drawn share the
// one drawing.
func TestChartDrawnOnce(t *testing.T) {
	srv := exampleServer(t)
	ix := exIndex(srv)
	sp := ix.chartByID["history-chart0"]
	const n = 8
	start := make(chan struct{})
	svgs := make(chan string, n)
	for range n {
		go func() {
			<-start
			svg, err := srv.drawChart(context.Background(), "ex", "history-chart0", sp, 640, 240, alertGreen)
			if err != nil {
				t.Error(err)
			}
			svgs <- string(svg)
		}()
	}
	close(start)
	first := <-svgs
	for range n - 1 {
		if <-svgs != first {
			t.Error("requests got different drawings")
		}
	}
	if d := srv.draws.Load(); d != 1 {
		t.Errorf("%d concurrent requests drew the chart %d times, want once", n, d)
	}
}

// When the request drawing a chart goes away before an engine is free, a
// request waiting on it draws the chart itself.
func TestChartDrawLeaderGone(t *testing.T) {
	srv := exampleServer(t)
	sp := exIndex(srv).chartByID["history-chart0"]
	cs := srv.chartSource("history-chart0")
	key := fmt.Sprintf("%s|%s|%d|%d|%s", "ex", "history-chart0", 640, 240, alertGreen)
	c := &chartCall{done: make(chan struct{})}
	srv.chartMu.Lock()
	srv.drawing[key+"|"+cs.stamp(sp)] = c
	srv.chartMu.Unlock()

	got := make(chan error, 1)
	go func() {
		svg, err := srv.drawChart(context.Background(), "ex", "history-chart0", sp, 640, 240, alertGreen)
		if err == nil && !strings.Contains(string(svg), "<svg") {
			err = errors.New("no drawing")
		}
		got <- err
	}()
	time.Sleep(50 * time.Millisecond) // the request is waiting on c
	srv.chartMu.Lock()
	delete(srv.drawing, key+"|"+cs.stamp(sp))
	srv.chartMu.Unlock()
	c.err = context.Canceled
	close(c.done)
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Minute): // an engine starts slowly under -race
		t.Fatal("the waiting request never drew the chart")
	}
	if d := srv.draws.Load(); d != 1 {
		t.Errorf("drawn %d times, want once", d)
	}
}

// A drawing that panics still releases the requests waiting for it, with
// an error, and leaves nothing behind for the next requests to wait on.
func TestChartDrawPanics(t *testing.T) {
	srv := exampleServer(t)
	c := &chartCall{done: make(chan struct{})}
	srv.chartMu.Lock()
	srv.drawing["x"] = c
	srv.chartMu.Unlock()
	func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic didn't reach the request")
			}
		}()
		srv.drawShared(c, "x", func() (template.HTML, error) { panic("broken") })
	}()
	select {
	case <-c.done:
	default:
		t.Fatal("the waiters weren't released")
	}
	if c.err == nil {
		t.Error("the waiters got no error")
	}
	srv.chartMu.Lock()
	defer srv.chartMu.Unlock()
	if len(srv.drawing) != 0 {
		t.Errorf("left behind: %v", srv.drawing)
	}
}
