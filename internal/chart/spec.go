// Package chart describes a site file's chart sections, with LCARdS's chart
// card's options and defaults, and writes each as an LCARdS chart card
// config (LCARdS), which internal/echarts draws (decisions/0013).
package chart

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Chart types: LCARdS's. Its 3D charts (bar3D, surface, scatter3D) need
// WebGL in the browser, so they aren't offered.
const (
	Line        = "line"
	Area        = "area"
	Column      = "column"
	Bar         = "bar" // horizontal bars
	Scatter     = "scatter"
	RangeArea   = "rangeArea"
	Candlestick = "candlestick"
	BoxPlot     = "boxPlot"
	RangeBar    = "rangeBar" // a timeline of states
	Heatmap     = "heatmap"
	Calendar    = "calendar"
	ThemeRiver  = "themeRiver"
	PolarBar    = "polarBar" // a 24-hour clock of bars
	Pie         = "pie"
	Donut       = "donut"
	PolarArea   = "polarArea"
	RadialBar   = "radialBar" // gauge rings
	Gauge       = "gauge"     // a needle dial
	Radar       = "radar"
	Treemap     = "treemap"
	Sunburst    = "sunburst"
	Sankey      = "sankey"
	BarRace     = "barRace" // a ranking
)

// The values each option takes, in documentation order.
var (
	Types = []string{Line, Area, Column, Bar, Scatter, RangeArea, Candlestick, BoxPlot, RangeBar, Heatmap, Calendar, ThemeRiver, PolarBar,
		Pie, Donut, PolarArea, RadialBar, Gauge, Radar, Treemap, Sunburst, Sankey, BarRace}
	// ValueTypes show each series' latest value (or with statistics its
	// total over the span), not its history.
	ValueTypes   = []string{Pie, Donut, PolarArea, RadialBar, Gauge, Radar, Treemap, Sunburst, Sankey, BarRace}
	ValueFormats = []string{"percent"} // value_format, the flat name of gauge: { percent: true }
	SeriesTypes  = []string{Line, Area, Column, Bar, Scatter}
	Curves       = []string{"smooth", "straight", "stepline", "monotoneCubic"}
	StatTypes    = []string{"mean", "min", "max", "sum", "state", "change"}
	StatPeriods  = []string{"5minute", "hour", "day", "week", "month"}
	GroupFuncs   = []string{"avg", "min", "max", "median", "sum", "first", "last", "delta", "diff", "minmax", "ohlc", "box"}
	GroupFills   = []string{"last", "null", "zero"}
)

// ArrayFuncs are the group_by funcs whose buckets are several values, each
// for the chart type that draws them, which needs it.
var ArrayFuncs = map[string]string{RangeArea: "minmax", Candlestick: "ohlc", BoxPlot: "box"}

// Chart types with value axes, and those that draw reference lines (thresholds,
// the zero line) and state bands: LCARdS's chart-type-options.js.
var (
	CartesianTypes = []string{Line, Area, Column, Bar, Scatter, RangeArea, Candlestick, BoxPlot}
	ReferenceTypes = []string{Line, Area, Column, Scatter, RangeArea, Candlestick, BoxPlot}
)

// SettingTypes are the chart types each of a chart's settings (and its
// style's) applies to, where not every type: LCARdS's chart-type-options.js.
var SettingTypes = map[string][]string{
	"yaxis":       CartesianTypes,
	"state_bands": ReferenceTypes,
	"thresholds":  ReferenceTypes,
	"zero_line":   ReferenceTypes,
	"gauge":       {RadialBar, Gauge},
	"radar":       {Radar},
}

// SourceSettingTypes are the chart types each of a source's settings applies
// to, where not every type: LCARdS's chart-type-options.js.
var SourceSettingTypes = map[string][]string{
	"type":         SeriesTypes,
	"curve":        append([]string{RangeArea}, SeriesTypes...),
	"stroke_dash":  append([]string{RangeArea}, SeriesTypes...),
	"stroke_width": append([]string{RangeArea, BoxPlot}, SeriesTypes...),
	"yaxis_id":     CartesianTypes,
	"states":       {RangeBar},
	"min_duration": {RangeBar},
	"path":         {Sunburst},
	"feeds":        {Sankey},
	"part_of":      {Sankey},
}

// Applies reports whether a setting does something on a chart type, by
// SettingTypes or SourceSettingTypes.
func Applies(table map[string][]string, setting, typ string) bool {
	types, ok := table[setting]
	if !ok {
		return true
	}
	for _, t := range types {
		if t == typ {
			return true
		}
	}
	return false
}

// Defaults, as in LCARdS.
const (
	DefaultSpan        = 24 * time.Hour
	DefaultRadialStart = -90.0 // degrees, 0 at the top: a half circle
	DefaultRadialEnd   = 90.0
	DefaultGaugeStart  = -135.0
	DefaultGaugeEnd    = 135.0
	DefaultGaugeMin    = 0.0 // a gauge's range, as LCARdS fills one: a percentage
	DefaultGaugeMax    = 100.0
	DefaultGaugeHollow = 65.0 // percent of the radius
)

// IsValue reports chart types that show each series' latest value.
func IsValue(typ string) bool {
	for _, t := range ValueTypes {
		if t == typ {
			return true
		}
	}
	return false
}

// IsSeries reports chart types that draw each series as a line, area, bars or
// points along time.
// WholeHistory reports whether every state recorded for a source reaches
// the chart's code: it reads history, not statistics, and its readings are
// added up (a heatmap, a calendar, a candlestick …, or group_by) rather
// than thinned to the pixels a line has.
func WholeHistory(typ string, s Series) bool {
	switch {
	case s.Stats != nil:
		return false
	case s.Group != nil:
		return true
	}
	return !IsValue(typ) && !IsSeries(typ)
}

// LongHistory is the span past which a chart that adds up a source's whole
// history is better drawn from statistics.
const LongHistory = 48 * time.Hour

func IsSeries(typ string) bool {
	for _, t := range SeriesTypes {
		if t == typ {
			return true
		}
	}
	return false
}

// The words a state band's states and colors take for a class of states,
// as well as exact states.
const (
	StatesActive      = "active"
	StatesInactive    = "inactive"
	StatesUnavailable = "unavailable"
	StatesDefault     = "default" // color only: every state without its own
)

// Spec is one chart: a chart section of the site file.
type Spec struct {
	Type       string        // chart_type
	Span       time.Duration // graph_span
	Height     string        // a CSS length; "" = the stylesheet's
	Axes       []Axis        // the value axes; at least one
	Thresholds []Threshold   // on the first axis
	ZeroLine   bool          // on the first axis
	Legend     *bool         // nil = shown when there are two or more series, and on a pie or donut
	Series     []Series
	Bands      []Band // shaded behind the series

	// style.gauge: a gauge's or radial bar's arc, in degrees clockwise from
	// the top, and its range (nil = 0 or 100); a radial bar's empty middle
	// and what it shows.
	GaugeStart, GaugeEnd float64
	GaugeMin, GaugeMax   *float64
	GaugeHollow          float64 // the empty middle, percent of the radius (0–95)
	GaugeTotal           bool    // the sum of the rings in the center
	GaugePercent         bool    // values as a percentage of the range

	RadarMin, RadarMax *float64 // style.radar: every spoke's scale; nil = LCARdS's
}

// Axis is a value axis. Series use the first unless they name another.
type Axis struct {
	ID       string
	Hidden   bool     // scales its series but shows no labels
	Opposite bool     // labeled on the right
	Min, Max *float64 // nil = fitted to the data
	Decimals *int     // nil = as many as the step needs
}

// Band shades the stretches of time an entity (or one of its attributes)
// held some states, behind a chart's series.
type Band struct {
	Entity      string
	Attribute   string            // "" = the state
	States      []string          // exact states, or active, inactive, unavailable
	MinDuration time.Duration     // shorter states join the one before
	Color       string            // "" = a color per state
	Colors      map[string]string // per state, or per class: active, inactive, unavailable, default
	Opacity     *float64
	Label       bool // write the state at the top of each band
	Line        int  // in the site file
}

// Threshold is a reference line across the chart at a value.
type Threshold struct {
	Value float64
	Label string
	Color string // "" = the alert red
	Dash  bool
}

// Series is one entity plotted on a chart: an item of a chart section.
type Series struct {
	Entity      string
	Label       string // "" = the entity's friendly name
	Color       string // "" = the next chart color
	Unit        string // "" = the entity's unit
	Decimals    *int   // nil = LCARdS's default
	Type        string // line, area, column, bar or scatter; "" = the chart's
	Curve       string // "" = LCARdS's default
	StrokeWidth *float64
	StrokeDash  *float64
	Opacity     *float64
	Stats       *Stats            // plot long-term statistics instead of history
	Group       *Group            // combine readings into time buckets
	Axis        int               // index into Spec.Axes
	AxisID      string            // yaxis_id, as written
	Draw        []string          // rangeBar: the states to draw (LCARdS's states); nil = all
	States      map[string]string // rangeBar: the words on its bars, for Home Assistant's translations
	MinDuration time.Duration     // rangeBar: shorter states join the one before
	Path        []string          // sunburst: the rings it sits in, inner first
	Feeds       string            // sankey: the box it supplies
	PartOf      string            // sankey: the box it is part of
}

// Stats picks which of Home Assistant's long-term statistics to plot.
type Stats struct {
	Type   string // mean, min, max, sum, state, change
	Period string // 5minute, hour, day, week, month
}

// Group combines the readings in each time bucket into one value.
type Group struct {
	Func     string
	Duration time.Duration
	Fill     string // last, null, zero
}

var durationRe = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*([a-z]+)$`)

// durationUnits are LCARdS's duration units: a month is 30 days and a year
// 365.
var durationUnits = map[string]time.Duration{
	"s": time.Second, "sec": time.Second, "second": time.Second,
	"m": time.Minute, "min": time.Minute, "minute": time.Minute,
	"h": time.Hour, "hr": time.Hour, "hour": time.Hour,
	"d": 24 * time.Hour, "day": 24 * time.Hour,
	"w": 7 * 24 * time.Hour, "week": 7 * 24 * time.Hour,
	"mo": 30 * 24 * time.Hour, "month": 30 * 24 * time.Hour,
	"y": 365 * 24 * time.Hour, "year": 365 * 24 * time.Hour,
}

// ParseDuration reads a duration as LCARdS writes them: a number and a unit
// (s, min or m, h, d, w, mo, y), spelled out or plural too: 30min, 1.5h,
// 2days, 1w.
func ParseDuration(s string) (time.Duration, error) {
	m := durationRe.FindStringSubmatch(strings.ToLower(strings.TrimSpace(s)))
	if m == nil {
		return 0, fmt.Errorf("duration %q: write a number and a unit, like 30min, 6h, 2d or 1w", s)
	}
	unit, ok := durationUnits[m[2]]
	if !ok {
		unit, ok = durationUnits[strings.TrimSuffix(m[2], "s")]
	}
	if !ok {
		return 0, fmt.Errorf("duration %q: unknown unit %q (use s, min, h, d, w, mo or y)", s, m[2])
	}
	n, _ := strconv.ParseFloat(m[1], 64)
	d := time.Duration(n * float64(unit))
	if d <= 0 {
		return 0, fmt.Errorf("duration %q must be longer than nothing", s)
	}
	return d, nil
}

// GaugeRange is a gauge's or radial bar's range: style.gauge's min and max,
// else 0 to 100.
func GaugeRange(sp Spec) (lo, hi float64) {
	lo, hi = DefaultGaugeMin, DefaultGaugeMax
	if sp.GaugeMin != nil {
		lo = *sp.GaugeMin
	}
	if sp.GaugeMax != nil {
		hi = *sp.GaugeMax
	}
	if hi <= lo {
		hi = lo + 1
	}
	return lo, hi
}

// RefreshSeconds is how often a chart of a span is drawn again: about a
// pixel's worth of time across the chart, from 15 seconds to 5 minutes.
func RefreshSeconds(span time.Duration) int {
	return max(15, min(300, int(span.Seconds()/300)))
}

// PeriodLength is how long a statistics period lasts (a month as 30 days).
func PeriodLength(p string) time.Duration {
	switch p {
	case "5minute":
		return 5 * time.Minute
	case "day":
		return 24 * time.Hour
	case "week":
		return 7 * 24 * time.Hour
	case "month":
		return 30 * 24 * time.Hour
	}
	return time.Hour
}
