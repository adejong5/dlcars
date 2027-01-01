package server

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"math"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/echarts"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// historyCache keeps what charts have read from Home Assistant's recorder, so
// a refresh asks only for what changed since, and charts on several consoles
// share one read. An entity no site's chart names by its id, which a
// template named, is dropped once no chart has read it for unread: such a
// template may name any entity over time.
type historyCache struct {
	h     ha.Historian
	mu    sync.Mutex
	hist  map[string]*histEntry      // entity, or entity@attribute
	stats map[string]*statEntry      // entity|period
	named map[string]map[string]bool // site → the entities its charts name by id
	swept time.Time                  // when unread entries were last dropped
}

// Re-read history at most this often, and statistics (which Home Assistant
// writes every 5 minutes, or hourly) as LCARdS does. Drop an entry no chart
// has read for unread, a while longer than the slowest chart's default
// timer (chart.RefreshSeconds; a chart with a longer refresh reads its
// history again), looking at most every sweepEvery.
const (
	unread         = time.Hour
	sweepEvery     = time.Minute
	histFresh      = 10 * time.Second
	statsFresh     = 5 * time.Minute
	statsFreshLong = time.Hour // day, week and month periods
)

type histEntry struct {
	used   time.Time // when a chart last asked for it; under historyCache.mu
	mu     sync.Mutex
	span   time.Duration // the longest window asked for: older points are dropped
	to     time.Time     // read up to here
	points []ha.Point
}

type statEntry struct {
	used  time.Time // when a chart last asked for it; under historyCache.mu
	mu    sync.Mutex
	from  time.Time
	read  time.Time
	stats []ha.Stat
}

func newHistoryCache(h ha.Historian) *historyCache {
	return &historyCache{h: h, hist: map[string]*histEntry{}, stats: map[string]*statEntry{}, named: map[string]map[string]bool{}}
}

// name records the entities a site's charts name by id (chartEntities),
// which are kept however long no chart reads them; nil forgets the site.
func (c *historyCache) name(site string, ids []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if ids == nil {
		delete(c.named, site)
		return
	}
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	c.named[site] = set
}

// isNamed reports whether a site's chart names the entity by id. c.mu is
// held.
func (c *historyCache) isNamed(id string) bool {
	for _, set := range c.named {
		if set[id] {
			return true
		}
	}
	return false
}

// chartEntities are the entities a site's charts name by id: their
// sources' and bands', not those a template names.
func chartEntities(st *site.Site) []string {
	ids := []string{}
	add := func(id string) {
		if id != "" && !tpl.IsID(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, p := range st.Pages {
		for _, col := range p.Sections() {
			for _, sec := range col {
				if sec.Chart == nil {
					continue
				}
				for _, se := range sec.Chart.Series {
					add(se.Entity)
				}
				for _, b := range sec.Chart.Bands {
					add(b.Entity)
				}
			}
		}
	}
	return ids
}

// history returns an entity's states (or an attribute's values) from start
// to now, beginning with the one at start. On a failed read it returns what
// it has, with the error.
func (c *historyCache) history(ctx context.Context, id, attribute string, start, now time.Time) ([]ha.Point, error) {
	key := id
	if attribute != "" {
		key += "@" + attribute
	}
	c.mu.Lock()
	c.sweep(now)
	e := c.hist[key]
	if e == nil {
		e = &histEntry{}
		c.hist[key] = e
	}
	e.used = now
	c.mu.Unlock()

	e.mu.Lock()
	defer e.mu.Unlock()
	span := now.Sub(start)
	switch {
	case e.points == nil || span > e.span:
		ps, err := c.h.History(ctx, id, attribute, start, now)
		if err != nil {
			return e.points, err
		}
		e.points, e.span, e.to = ps, span, now
	case now.Sub(e.to) >= histFresh:
		ps, err := c.h.History(ctx, id, attribute, e.to, now)
		if err != nil {
			return e.points, err
		}
		for _, p := range ps {
			if n := len(e.points); n == 0 || p.T.After(e.points[n-1].T) {
				e.points = append(e.points, p)
			}
		}
		e.to = now
		e.points = trimPoints(e.points, now.Add(-e.span))
	}
	return e.points, nil
}

// sweep drops the entries of entities no site's chart names by id that no
// chart has read for unread, once every sweepEvery. A request still using
// one keeps its own copy. c.mu is held.
func (c *historyCache) sweep(now time.Time) {
	if now.Sub(c.swept) < sweepEvery {
		return
	}
	c.swept = now
	for k, e := range c.hist {
		id, _, _ := strings.Cut(k, "@")
		if now.Sub(e.used) >= unread && !c.isNamed(id) {
			delete(c.hist, k)
		}
	}
	for k, e := range c.stats {
		id, _, _ := strings.Cut(k, "|")
		if now.Sub(e.used) >= unread && !c.isNamed(id) {
			delete(c.stats, k)
		}
	}
}

// trimPoints drops points before from, keeping the last of them: the state
// the window starts in.
func trimPoints(ps []ha.Point, from time.Time) []ha.Point {
	i := 0
	for i+1 < len(ps) && !ps[i+1].T.After(from) {
		i++
	}
	if i == 0 {
		return ps
	}
	return append([]ha.Point(nil), ps[i:]...)
}

// statistics returns an entity's statistics for each period from start to
// now, read again once Home Assistant will have written a new period.
func (c *historyCache) statistics(ctx context.Context, id, period string, start, now time.Time) ([]ha.Stat, error) {
	key := id + "|" + period
	c.mu.Lock()
	c.sweep(now)
	e := c.stats[key]
	if e == nil {
		e = &statEntry{}
		c.stats[key] = e
	}
	e.used = now
	c.mu.Unlock()

	fresh := statsFresh
	if period == "day" || period == "week" || period == "month" {
		fresh = statsFreshLong
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stats == nil || start.Before(e.from) || now.Sub(e.read) >= fresh {
		st, err := c.h.Statistics(ctx, id, start, now, period)
		if err != nil {
			return e.stats, err
		}
		e.stats, e.from, e.read = st, start, now
	}
	return e.stats, nil
}

// chartView is a chart section's place on its page: the box the browser
// fills by asking for the chart at its size (frame.html adds the size).
type chartView struct {
	ID     string
	Height string // CSS length; "" = the stylesheet's
	Live   bool   // redrawn with each state change of its entities (the SSE stream)
}

// valueEvery is how often a pie, donut or gauge is drawn again: a fallback,
// since a state change redraws it at once (the SSE stream).
const valueEvery = 60

func (s *Server) chartSlot(id string, sp *chart.Spec) chartView {
	return chartView{ID: id, Height: sp.Height, Live: chart.IsValue(sp.Type)}
}

// The chart size when the browser doesn't say, and the sizes accepted.
const (
	chartWidth, chartHeight = 600, 200
	chartMinSize            = 40
	chartMaxSize            = 4000
)

// chartTokens are the LCARdS theme tokens a chart's defaults read
// (chartStyleDefaults): Duotronic LCARS's chart roles and font, and the
// text size font gives (chartFont).
func chartTokens(font int) map[string]any {
	return map[string]any{
		"components.chart.colors": []string{"var(--chart-1-color)", "var(--chart-2-color)", "var(--chart-3-color)",
			"var(--chart-4-color)", "var(--chart-5-color)", "var(--chart-6-color)"},
		"components.chart.gridColor":   "var(--chart-grid-color)",
		"components.chart.axisColor":   "var(--chart-axis-color)",
		"components.chart.strokeWidth": 2,
		"components.chart.fontFamily":  render.ChartFont, // drawn into the page, which defines it
		"components.chart.fontSize":    font,
	}
}

// A chart's text size in px, which its legend, axes and labels are sized
// from: chartRem of the page's rem, so a chart's text keeps its place among
// the page's on every screen; chartFontSize when the browser doesn't say.
// A narrow chart's is no more than its width over chartFontPer, and
// chartFontSize at least, so a legend of three names stays on its one row.
const (
	chartRem      = 0.75
	chartFontSize = 12
	chartFontMin  = 9
	chartFontMax  = 32
	chartFontPer  = 34
)

// chartFont is the text size of a chart w px wide on a page whose rem is
// that many px.
func chartFont(rem float64, w int) int {
	if !(rem > 0) {
		return chartFontSize
	}
	font := max(chartFontMin, min(chartFontMax, int(math.Round(rem*chartRem))))
	return min(font, max(chartFontSize, w/chartFontPer))
}

// chartsKept is how many drawings are kept at most, the oldest dropped
// first: enough for dozens of charts on a few screen sizes, and a bound
// on what a console asking for size after size can make the server keep.
const chartsKept = 256

// chartSource is where a chart's readings come from: Home Assistant (or the
// mock), or for the component demo a mock of its own.
type chartSource struct {
	src  ha.Source
	hist *historyCache // nil when the source keeps no history
}

// demoEntity is the component demo chart's entity, with the mock's
// fabricated history between demoRange's ends.
const demoEntity = "sensor.demo_temperature"

var demoRange = [2]float64{55, 85}

func (s *Server) chartSource(id string) chartSource {
	if id != demoChartID {
		return chartSource{src: s.src, hist: s.hist}
	}
	s.demoOnce.Do(func() {
		m := ha.NewMock()
		m.HintRange(demoEntity, demoRange[0], demoRange[1])
		s.demo = chartSource{src: m, hist: newHistoryCache(m)}
	})
	return s.demo
}

// serveChart answers a chart's request with its drawing at the size the
// browser gives (w and h), its text sized for the page's rem (f), or a note when it can't be drawn. site is the
// chart's site ("" for the component demo's); results are its templates'
// (resultsPrint), "" for a chart without.
func (s *Server) serveChart(w http.ResponseWriter, r *http.Request, site, id string, sp *chart.Spec, results string) {
	width, _ := strconv.Atoi(r.FormValue("w"))
	height, _ := strconv.Atoi(r.FormValue("h"))
	rem, _ := strconv.ParseFloat(r.FormValue("f"), 64)
	ix, _ := s.siteIndex(site)
	every := s.chartEvery(ix, id, sp)
	svg, err := s.drawChart(r.Context(), site, id, sp, results, width, height, chartFont(rem, fitSize(width, chartWidth)), every, s.pageTheme(r.Context(), site, chartPage(id)), s.shownAlert(r, site))
	var many tooManyReadings
	switch {
	case errors.As(err, &many):
		s.log.Warn("chart: too many readings to draw; give the source statistics (statistics: { period: hour }), or a shorter graph_span",
			"chart", id, "entity", many.entity, "readings", many.n, "most", maxChartRows)
		svg = `<span class="chart-empty">TOO MANY READINGS</span>`
	case err != nil:
		s.log.Error("draw chart", "chart", id, "err", err)
		svg = `<span class="chart-empty">NO DATA</span>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	// The browser asks for the chart again this long after it arrives
	// (page.js): a template's new refresh applies from the next drawing.
	w.Header().Set("X-Redraw-After", strconv.FormatFloat(every.Seconds(), 'f', -1, 64))
	io.WriteString(w, string(svg))
}

// drawChart draws a chart section w by h pixels, its text sized from font
// px, in theme's colors, or
// returns the drawing made a moment ago for the same size, states and
// template results: within half of every, how often it is drawn again, and
// never less than histFresh, so a short refresh with no new states reuses
// the drawing. Requests that come while the same drawing is being made
// share it.
func (s *Server) drawChart(ctx context.Context, site, id string, sp *chart.Spec, results string, w, h, font int, every time.Duration, theme, alert string) (template.HTML, error) {
	w, h = fitSize(w, chartWidth), fitSize(h, chartHeight)
	if font <= 0 {
		font = chartFontSize
	}
	key := fmt.Sprintf("%s|%s|%d|%d|%d|%s|%s", site, id, w, h, font, alert, theme)
	cs := s.chartSource(id)
	fresh := max(every/2, histFresh)
	if chart.IsValue(sp.Type) {
		fresh = valueEvery * time.Second
	}
	return s.chartDrawings.get(ctx, key, cs.stamp(sp)+results, func() (template.HTML, time.Duration, error) {
		svg, err := s.renderChart(ctx, cs, sp, id, w, h, font, theme, alert)
		return svg, fresh, err
	})
}

// renderChart draws a chart on an engine.
func (s *Server) renderChart(ctx context.Context, cs chartSource, sp *chart.Spec, id string, w, h, font int, theme, alert string) (template.HTML, error) {
	req := s.chartRequest(ctx, cs, sp, w, h, font)
	if err := checkReadings(sp, req); err != nil {
		return "", err
	}
	req.Vars = s.alertVarsFor(theme, alert)
	// The stack as an attribute can hold it: the stylesheets' has double
	// quotes, which would end the style attribute a label's font is in.
	req.Vars["--font-stack"] = render.FontFamily
	out, err := s.charts.Render(ctx, req, id, chartPage(id))
	if err != nil {
		return "", err
	}
	return template.HTML(out), nil // the chart engine's own SVG document
}

// maxChartRows is the most readings one source may bring a chart. A line's
// are thinned to its pixels long before this; a chart that adds readings
// up (a heatmap, a calendar …) gets them all, and past this the slowest
// take longer than the engine's time limit on a small computer, or fail.
const maxChartRows = 20000

// tooManyReadings is a source with more than maxChartRows readings.
type tooManyReadings struct {
	entity string
	n      int
}

func (e tooManyReadings) Error() string {
	return fmt.Sprintf("%s: %d readings, more than %d", e.entity, e.n, maxChartRows)
}

// checkReadings refuses a chart a source of which brings too many readings
// to draw, before the engine spends its time limit on it.
func checkReadings(sp *chart.Spec, req echarts.Request) error {
	check := func(entity string, rows any) error {
		if r, ok := rows.([]echarts.Row); ok && len(r) > maxChartRows {
			return tooManyReadings{entity, len(r)}
		}
		return nil
	}
	for i, rows := range req.Rows {
		if err := check(sp.Series[i].Entity, rows); err != nil {
			return err
		}
	}
	for i, rows := range req.BandRows {
		if err := check(sp.Bands[i].Entity, rows); err != nil {
			return err
		}
	}
	return nil
}

// forgetCharts drops the drawings kept of a site's charts, on its reload,
// those of the charts gone says (nil: all), and tells the history cache
// which entities they name now (st), or none (nil, when the site is gone).
func (s *Server) forgetCharts(name string, st *site.Site, gone func(id string) bool) {
	s.chartDrawings.forget(func(key string) bool {
		rest, ok := strings.CutPrefix(key, name+"|")
		if !ok {
			return false
		}
		id, _, _ := strings.Cut(rest, "|")
		return gone == nil || gone(id)
	})
	if s.hist == nil {
		return
	}
	var ids []string
	if st != nil {
		ids = chartEntities(st)
	}
	s.hist.name(name, ids)
}

func fitSize(n, def int) int {
	if n < chartMinSize || n > chartMaxSize {
		return def
	}
	return n
}

// chartPage is the page a chart is on, relative to the document's base: its
// id less its "-chart<n>".
func chartPage(id string) string {
	if id == demoChartID {
		return tabComponents
	}
	if i := strings.LastIndex(id, "-chart"); i > 0 {
		return id[:i]
	}
	return id
}

// stamp is the states of a chart's entities.
func (cs chartSource) stamp(sp *chart.Spec) string {
	var b strings.Builder
	for _, se := range sp.Series {
		st, _ := cs.src.State(se.Entity)
		b.WriteString(st.State)
		b.WriteByte(0)
	}
	for _, bd := range sp.Bands {
		st, _ := cs.src.State(bd.Entity)
		b.WriteString(st.State)
		b.WriteByte(0)
	}
	return b.String()
}

// chartRequest gathers what a chart shows: its config, the entities' states,
// and each series' history or statistics over the chart's span. A chart of
// latest values (a pie, a gauge, a radar …) shows each entity's current
// state, unless the series asks for statistics or group_by, which come from
// the recorder.
func (s *Server) chartRequest(ctx context.Context, cs chartSource, sp *chart.Spec, w, h, font int) echarts.Request {
	now := time.Now()
	start := now.Add(-sp.Span)
	loc := time.Local
	if cs.hist != nil {
		loc = cs.hist.h.Location()
	}
	req := echarts.Request{
		Config: sp.LCARdS(), States: map[string]echarts.State{}, Now: now.UnixMilli(), Width: w, Height: h,
		TimeZone: zoneName(loc), Language: "en", Tokens: chartTokens(font),
		Rows: make([]any, len(sp.Series)), BandRows: make([]any, len(sp.Bands)),
	}
	state := func(id string) {
		if st, ok := cs.src.State(id); ok {
			req.States[id] = echarts.State{State: st.State, Attributes: st.Attributes}
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	value := chart.IsValue(sp.Type)
	sources, _ := req.Config["sources"].([]any)
	for i, se := range sp.Series {
		state(se.Entity)
		if i < len(sources) {
			if m, ok := sources[i].(map[string]any); ok {
				st, _ := cs.src.State(se.Entity)
				m["name"] = chartName(se, st)
			}
		}
		if len(se.States) > 0 {
			if req.Words == nil {
				req.Words = map[string]map[string]string{}
			}
			req.Words[se.Entity] = chartWords(se.States)
		}
		switch {
		case value && se.Stats == nil && se.Group == nil:
			if st, ok := cs.src.State(se.Entity); ok {
				req.Rows[i] = []echarts.Row{{S: st.State, LU: float64(now.UnixMilli()) / 1000}}
			}
		case cs.hist == nil:
		case se.Stats != nil:
			// from a period earlier, so the first period in the window is whole
			st, err := cs.hist.statistics(ctx, se.Entity, se.Stats.Period, start.Add(-chart.PeriodLength(se.Stats.Period)), now)
			if err != nil {
				s.log.Warn("chart: read statistics", "entity", se.Entity, "err", err)
			}
			if st != nil {
				req.Rows[i] = statRows(st)
			}
		default:
			ps, err := cs.hist.history(ctx, se.Entity, "", start, now)
			if err != nil {
				s.log.Warn("chart: read history", "entity", se.Entity, "err", err)
			}
			if ps != nil {
				rows := historyRows(ps, "")
				// thinned to the pixels a line has; a chart that adds readings
				// up (a heatmap, a 24-hour clock) gets them all
				if chart.IsSeries(sp.Type) && se.Group == nil {
					rows = thinRows(rows, start, now, w)
				}
				req.Rows[i] = rows
			}
		}
	}
	for i, b := range sp.Bands {
		state(b.Entity)
		if cs.hist == nil {
			continue
		}
		ps, err := cs.hist.history(ctx, b.Entity, b.Attribute, start, now)
		if err != nil {
			s.log.Warn("chart: read history", "entity", b.Entity, "attribute", b.Attribute, "err", err)
		}
		if ps != nil {
			req.BandRows[i] = historyRows(ps, b.Attribute)
		}
	}
	return req
}

// historyRows writes history as Home Assistant's history stream does; an
// attribute's values go under its name, as the stream's attributes.
func historyRows(ps []ha.Point, attribute string) []echarts.Row {
	rows := make([]echarts.Row, len(ps))
	for i, p := range ps {
		rows[i] = echarts.Row{S: p.S, LU: float64(p.T.UnixMilli()) / 1000}
		if attribute != "" {
			rows[i].A = map[string]any{attribute: p.S}
		}
	}
	return rows
}

// thinRows keeps, of each of n equal stretches of time from start to end,
// the earliest lowest and highest reading, in their order: a line through
// them looks the same n pixels wide, spikes included. Readings that aren't
// numbers (unavailable) are kept, since they break the line. Short
// histories are kept whole.
func thinRows(rows []echarts.Row, start, end time.Time, n int) []echarts.Row {
	if n < 1 || len(rows) <= 4*n {
		return rows
	}
	from, span := float64(start.UnixMilli())/1000, end.Sub(start).Seconds()
	out := make([]echarts.Row, 0, 2*n+2)
	lo, hi, bucket := -1, -1, -1
	var vlo, vhi float64
	flush := func() {
		switch {
		case lo < 0:
		case lo == hi:
			out = append(out, rows[lo])
		case lo < hi:
			out = append(out, rows[lo], rows[hi])
		default:
			out = append(out, rows[hi], rows[lo])
		}
		lo, hi = -1, -1
	}
	for i, r := range rows {
		v, err := strconv.ParseFloat(r.S, 64)
		if err != nil || v != v {
			flush()
			out = append(out, r)
			continue
		}
		b := int((r.LU - from) / span * float64(n))
		if b != bucket {
			flush()
			bucket = b
		}
		if lo < 0 || v < vlo {
			lo, vlo = i, v
		}
		if hi < 0 || v > vhi {
			hi, vhi = i, v
		}
	}
	flush()
	return out
}

// statRows writes statistics as Home Assistant's recorder sends them, without
// the summaries the sensor doesn't keep.
func statRows(st []ha.Stat) []echarts.StatRow {
	rows := make([]echarts.StatRow, len(st))
	for i, x := range st {
		rows[i] = echarts.StatRow{Start: x.T.UnixMilli(), Mean: kept(x.Mean), Min: kept(x.Min), Max: kept(x.Max),
			Sum: kept(x.Sum), State: kept(x.State), Change: kept(x.Change)}
	}
	return rows
}

func kept(v float64) *float64 {
	if v != v { // NaN: not kept
		return nil
	}
	return &v
}

// zoneName is a time zone's IANA name, which the chart code's clock needs:
// the server's own zone is read from TZ or the system's settings.
func zoneName(loc *time.Location) string {
	if n := loc.String(); n != "Local" && n != "" {
		return n
	}
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" {
		return tz
	}
	if b, err := os.ReadFile("/etc/timezone"); err == nil && strings.TrimSpace(string(b)) != "" {
		return strings.TrimSpace(string(b))
	}
	if target, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(target, "zoneinfo/"); i >= 0 {
			return target[i+len("zoneinfo/"):]
		}
	}
	return "UTC"
}

// chartFields are a chart section's templates: its sources' (with their
// templated entities) and its own. IDs are their results' ids, mirrors
// included. Redraw are the results that redraw the chart at once: a pie's,
// donut's or gauge's results, and a templated entity's own template (which
// names it) in place of its mirror, which its source follows. A chart over
// time is redrawn at once only when such a template names another entity;
// its other results show at its next timed redraw, as its entities' new
// states do.
type chartFields struct {
	Elems  []site.Elem
	Fields site.Fields
	IDs    []string
	Redraw []string
}

func newChartFields(sec site.Section) chartFields {
	cf := chartFields{Elems: sec.Elems, Fields: sec.Fields}
	add := func(ids *[]string, id string) {
		if !slices.Contains(*ids, id) {
			*ids = append(*ids, id)
		}
	}
	value := sec.Chart != nil && chart.IsValue(sec.Chart.Type)
	both := func(id string) {
		add(&cf.IDs, id)
		if value {
			add(&cf.Redraw, id)
		}
	}
	for _, e := range sec.Elems {
		if e.EntityTpl != nil {
			add(&cf.IDs, e.EntityTpl.ID())
			add(&cf.Redraw, tpl.ID(*e.EntityTpl.Of))
		}
		for _, t := range e.Fields.Templates() {
			both(tpl.ID(t))
		}
	}
	for _, t := range sec.Fields.Templates() {
		both(tpl.ID(t))
	}
	return cf
}

// resolveChart is a chart with its templates' results, once they have
// their first (up to firstResults), and its mirrors have caught up with
// their entities' templates (up to holdLimit): its sources' entities and
// settings, and its own. Results its settings can't take show in the
// Core. results is what of them makes another drawing (resultsPrint).
func (s *Server) resolveChart(ctx context.Context, id string, sp *chart.Spec, cf chartFields) (out *chart.Spec, results string) {
	s.awaitTemplates(ctx, cf.IDs)
	var mirrors []string
	for _, tid := range cf.IDs {
		if site.IsMirror(tid) {
			mirrors = append(mirrors, tid)
		}
	}
	if len(mirrors) > 0 {
		s.awaitPending(ctx, mirrors)
	}
	results = s.resultsPrint(cf.IDs)
	d := s.drawing("chart " + id)
	defer d.done()
	resolved, probs := site.ResolveChart(*sp, cf.Elems, cf.Fields, d.value, func(e site.Elem) string {
		st, _ := s.src.State(e.Entity)
		return tpl.Mirrored(st)
	})
	if len(probs) > 0 {
		for _, tid := range cf.IDs {
			if !site.IsMirror(tid) {
				d.note(tid, "the templates' results don't make a chart: "+probs[0])
			}
		}
	}
	return &resolved, results
}

// resultsPrint is what of templates' results changes a drawing: each
// result's value, and for a mirror the entity it names, not that entity's
// state, which a drawing reads as its own.
func (s *Server) resultsPrint(ids []string) string {
	var b strings.Builder
	for _, id := range ids {
		st, _ := s.src.State(id)
		if site.IsMirror(id) {
			b.WriteString(tpl.Mirrored(st))
		} else {
			b.WriteString(st.State)
		}
		b.WriteByte(0)
	}
	return b.String()
}

// chartName is a series' name as the chart draws it, in its legend, its
// tooltips and its labels: its label, else its entity's friendly name,
// else its entity id, in capitals, as the pages draw names, written in
// the chart's SVG because the chart sizes its labels by their text. Its
// unit, apart from it, keeps its case.
func chartName(se chart.Series, st ha.State) string {
	name := se.Label
	if name == "" {
		name, _ = st.Attributes["friendly_name"].(string)
	}
	if name == "" {
		name = se.Entity
	}
	return strings.ToUpper(name)
}

// chartWords are a rangeBar's state words as its bars draw them: in
// capitals, as the pages draw state words, written in the chart's SVG
// because the chart sizes its labels by their text.
func chartWords(states map[string]string) map[string]string {
	out := make(map[string]string, len(states))
	for k, w := range states {
		out[k] = strings.ToUpper(w)
	}
	return out
}
