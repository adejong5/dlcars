package server

import (
	"time"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/site"
)

// timing is a chart's or slider's refresh setting (site.Section.Refresh),
// or its template.
type timing struct {
	every time.Duration
	tpl   *site.Template
}

func timingOf(sec site.Section) timing {
	t := timing{every: sec.Refresh}
	if tp, ok := sec.Timing["refresh"]; ok {
		t.tpl = &tp
	}
	return t
}

// refresh is chart or slider id's refresh: its setting, or its template's
// result, read at each drawing; 0 for the default (none given, or a
// template with no good result: the Core says why).
func (s *Server) refresh(ix *index, id string) time.Duration {
	if ix == nil {
		return 0
	}
	t := ix.timing[id]
	if t.tpl == nil {
		return t.every
	}
	v, ok, _ := s.slotValue(id, "refresh", *t.tpl, site.KindDuration)
	if !ok {
		return 0
	}
	d, err := site.ParseRefresh(v)
	if err != nil {
		return 0
	}
	return d
}

// chartEvery is how long after a drawing chart id is drawn again on its
// timer: its refresh; by default, a chart over time about a pixel's worth
// of its span (chart.RefreshSeconds). A pie, donut or gauge is drawn again
// as its entities change (redrawGap), and on its timer as a fallback: at
// most its refresh, or valueEvery when that is shorter.
func (s *Server) chartEvery(ix *index, id string, sp *chart.Spec) time.Duration {
	d := s.refresh(ix, id)
	if chart.IsValue(sp.Type) {
		return max(d, valueEvery*time.Second)
	}
	if d > 0 {
		return d
	}
	return time.Duration(chart.RefreshSeconds(sp.Span)) * time.Second
}

// redrawGap is the shortest time between a pie's, donut's, gauge's or
// slider's redraws as its entities change: its refresh; 0 for none.
func (s *Server) redrawGap(ix *index, id string) time.Duration {
	return s.refresh(ix, id)
}
