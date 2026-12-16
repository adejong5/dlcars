package forecast

import (
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// offers is a source whose entities offer only some kinds of forecast.
type offers struct {
	*ha.MockSource
	kinds     map[string]bool
	mu        sync.Mutex
	asked     []string
	cancelled int
}

func (o *offers) SubscribeForecast(entity, kind string, report func(ha.ForecastResult)) func() {
	o.mu.Lock()
	o.asked = append(o.asked, kind)
	o.mu.Unlock()
	if !o.kinds[kind] {
		report(ha.ForecastResult{Error: "not_supported: no " + kind})
	} else {
		report(ha.ForecastResult{Forecast: []map[string]any{{"datetime": "2026-12-16T00:00:00Z", "temperature": 60.0}}})
	}
	return func() {
		o.mu.Lock()
		o.cancelled++
		o.mu.Unlock()
	}
}

func TestFollowerMock(t *testing.T) {
	src := ha.NewMock()
	f := New(src, src, quiet)
	f.SetSite("s", []string{"weather.demo"})
	st, ok := f.Source().State("forecast.demo")
	if !ok || st.State != "daily" {
		t.Fatalf("forecast %+v %v", st, ok)
	}
	if fc, _ := st.Attributes["forecast"].([]any); len(fc) != 5 {
		t.Errorf("entries %v", st.Attributes["forecast"])
	}
	// the rest of the source is the source's
	if st, _ := f.Source().State("weather.demo"); st.Attributes["temperature"] == nil {
		t.Errorf("weather %+v", st)
	}
	f.SetSite("s", nil)
	if _, ok := f.Source().State("forecast.demo"); ok {
		t.Error("a forecast no site shows is kept")
	}
}

// An entity without a daily forecast is followed by the next kind it
// offers; one with none says why.
func TestFollowerKinds(t *testing.T) {
	o := &offers{MockSource: ha.NewMock(), kinds: map[string]bool{"hourly": true}}
	f := New(o, o, quiet)
	defer f.Close()
	f.SetSite("s", []string{"weather.demo"})
	waitFor(t, func() bool {
		st, _ := f.Source().State("forecast.demo")
		return st.State == "hourly"
	})
	o.mu.Lock()
	if len(o.asked) != 3 {
		t.Errorf("asked %v", o.asked)
	}
	o.mu.Unlock()

	none := &offers{MockSource: ha.NewMock()}
	g := New(none, none, quiet)
	defer g.Close()
	g.SetSite("s", []string{"weather.demo"})
	waitFor(t, func() bool {
		st, _ := g.Source().State("forecast.demo")
		return st.State == "unavailable" && st.Attributes["error"] == "not_supported: no hourly"
	})
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		sleep()
	}
	t.Fatal("timed out")
}

func sleep() { <-time.After(5 * time.Millisecond) }
