package tpl

import (
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
)

// BenchmarkEvery runs a template that lists every state of an install of
// 2,000 entities, each with a dozen attributes: the costliest kind of
// template on an old server, which has 1 second (timeLimit).
func BenchmarkEvery(b *testing.B) {
	src := newStates()
	for i := range 2000 {
		attrs := map[string]any{"friendly_name": fmt.Sprintf("Entity %d", i), "unit_of_measurement": "°C", "device_class": "temperature"}
		for j := range 10 {
			attrs[fmt.Sprintf("attr_%d", j)] = []any{"some", "longer", "values", j, i}
		}
		st := "off"
		if i%3 == 0 {
			st = "on"
		}
		src.Set(ha.State{EntityID: fmt.Sprintf("sensor.e%d", i), State: st, Attributes: attrs})
	}
	r := New(src, slog.New(slog.NewTextHandler(io.Discard, nil)))
	tp := site.Template{Syntax: site.SyntaxJS, Source: "return Object.keys(states).filter(k => states[k].state === 'on').length"}
	r.runs[ID(tp)] = &run{t: tp, first: make(chan struct{})}
	b.ResetTimer()
	for range b.N {
		r.runOne(ID(tp), r.runs[ID(tp)])
	}
	st, _ := r.store.Get(ID(tp))
	if st.State != "667" {
		b.Fatalf("got %q %v", st.State, st.Attributes)
	}
}
