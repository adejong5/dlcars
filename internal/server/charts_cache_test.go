package server

import (
	"fmt"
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
