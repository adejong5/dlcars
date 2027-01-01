package server

import (
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/echarts"
	"github.com/adejong5/dlcars/internal/ha"
)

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
			svg, err := srv.drawChart(context.Background(), "ex", "history-chart0", sp, "", 640, 240, 0, time.Minute, "", alertGreen)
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
	if d := srv.chartDrawings.draws.Load(); d != 1 {
		t.Errorf("%d concurrent requests drew the chart %d times, want once", n, d)
	}
}

// An entity a template named that no chart has read for unread leaves the
// history cache; one still read stays, and so does one a site's chart
// names by id, read or not.
func TestHistoryCacheSweep(t *testing.T) {
	c := newHistoryCache(ha.NewMock())
	c.name("ex", []string{"sensor.demo_power"})
	ctx := context.Background()
	t0 := time.Now()
	read := func(id string, now time.Time) {
		if _, err := c.history(ctx, id, "", now.Add(-time.Hour), now); err != nil {
			t.Fatal(err)
		}
		if _, err := c.statistics(ctx, id, "hour", now.Add(-time.Hour), now); err != nil {
			t.Fatal(err)
		}
	}
	read("sensor.demo_temperature", t0)
	read("sensor.demo_humidity", t0)
	read("sensor.demo_power", t0)
	read("sensor.demo_temperature", t0.Add(unread/2))
	read("sensor.demo_temperature", t0.Add(unread))
	_, temp := c.hist["sensor.demo_temperature"]
	_, hum := c.hist["sensor.demo_humidity"]
	_, humStats := c.stats["sensor.demo_humidity|hour"]
	_, power := c.hist["sensor.demo_power"]
	_, powerStats := c.stats["sensor.demo_power|hour"]
	if !temp || hum || humStats || !power || !powerStats {
		t.Errorf("kept: temperature %v, humidity %v and its statistics %v, power %v and its statistics %v", temp, hum, humStats, power, powerStats)
	}
	c.name("ex", nil) // the site is gone
	read("sensor.demo_temperature", t0.Add(3*unread))
	if _, ok := c.hist["sensor.demo_power"]; ok {
		t.Error("a removed site's entity is kept")
	}
}

// A site's charts name their sources' and bands' entities by id, not a
// templated source's mirror.
func TestChartEntities(t *testing.T) {
	srv := themeServer(t, "", `
pages:
  - path: a
    title: A
    columns:
      - - type: chart
          sources: [{ entity: "sensor.{states.input_text.which.state}" }, { entity: sensor.demo_temperature }]
`)
	ix, _ := srv.siteIndex("t")
	if got := chartEntities(ix.site); !slices.Equal(got, []string{"sensor.demo_temperature"}) {
		t.Errorf("named: %v", got)
	}
	if !srv.hist.isNamed("sensor.demo_temperature") {
		t.Error("the history cache doesn't keep the site's entity")
	}
}

// A chart's text is sized from the page's rem, and each label's style
// attribute holds its whole font.
func TestChartTextSize(t *testing.T) {
	for _, c := range []struct {
		rem     float64
		w, want int
	}{
		{0, 640, 12}, {-1, 640, 12}, {22, 640, 17}, {19, 640, 14}, {15, 640, 11}, {4, 640, 9}, {400, 2000, 32},
		{22, 450, 13}, {22, 340, 12}, {22, 100, 12}, {15, 340, 11}, // a narrow chart
	} {
		if got := chartFont(c.rem, c.w); got != c.want {
			t.Errorf("chartFont(%v, %d) = %d, want %d", c.rem, c.w, got, c.want)
		}
	}
	srv := exampleServer(t)
	small := serve(t, srv, httptest.NewRequest("GET", "/ex/_/cells/history-chart0?w=640&h=240", nil)).Body.String()
	large := serve(t, srv, httptest.NewRequest("GET", "/ex/_/cells/history-chart0?w=640&h=240&f=22", nil)).Body.String()
	mustContain(t, small, "font: normal normal 12px Antonio,")
	mustContain(t, large, "font: normal normal 17px Antonio,")
	for _, svg := range []string{small, large} {
		if strings.Contains(svg, `px "`) || strings.Contains(svg, `font-family:"`) {
			t.Error("a label's font has a double quote, which ends its style attribute")
		}
	}
}
