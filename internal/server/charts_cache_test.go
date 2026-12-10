package server

import (
	"errors"

	"fmt"
	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/echarts"
	"testing"
	"time"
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
