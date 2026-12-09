package chart

import "strings"

// LCARdS is the chart as an LCARdS chart card's config (custom:lcards-chart),
// which the option builders internal/echarts runs draw. Only what the site
// file sets is written: everything else takes LCARdS's own defaults.
// Durations are milliseconds, which LCARdS reads as they are.
func (sp Spec) LCARdS() map[string]any {
	c := map[string]any{"chart_type": sp.Type, "graph_span": sp.Span.Milliseconds()}
	style := map[string]any{}

	if sp.Legend != nil {
		style["legend"] = map[string]any{"show": *sp.Legend}
	}
	switch {
	case sp.Type == RadialBar:
		style["gauge"] = map[string]any{"start_angle": sp.GaugeStart, "end_angle": sp.GaugeEnd, "hollow": sp.GaugeHollow,
			"total": sp.GaugeTotal, "percent": sp.GaugePercent}
		// LCARdS's radial bars run 0 to 100; a range is the series' own
		if sp.GaugeMin != nil || sp.GaugeMax != nil {
			lo, hi := GaugeRange(sp)
			style["echarts_options"] = map[string]any{"series": map[string]any{"min": lo, "max": hi}}
		}
	case sp.Type == Gauge:
		lo, hi := GaugeRange(sp)
		style["gauge"] = map[string]any{"start_angle": sp.GaugeStart, "end_angle": sp.GaugeEnd, "min": lo, "max": hi}
	case sp.Type == Radar:
		if sp.RadarMin != nil || sp.RadarMax != nil {
			r := map[string]any{}
			setPtr(r, "min", sp.RadarMin)
			setPtr(r, "max", sp.RadarMax)
			style["radar"] = r
		}
	case Applies(SettingTypes, "yaxis", sp.Type):
		if axes := sp.lcardsAxes(); axes != nil {
			c["yaxis"] = axes
		}
	}
	for _, t := range sp.Thresholds {
		th := map[string]any{"value": t.Value}
		if t.Label != "" {
			th["label"] = t.Label
		}
		if t.Color != "" {
			th["color"] = t.Color
		}
		if t.Dash {
			th["dash"] = true
		}
		style["thresholds"] = append(asList(style["thresholds"]), th)
	}
	if sp.ZeroLine {
		style["zero_line"] = true
	}
	if len(style) > 0 {
		c["style"] = style
	}

	var sources []any
	for _, s := range sp.Series {
		sources = append(sources, s.lcards())
	}
	c["sources"] = sources
	var bands []any
	for _, b := range sp.Bands {
		bands = append(bands, b.lcards())
	}
	if bands != nil {
		c["state_bands"] = bands
	}
	return c
}

// lcardsAxes is the yaxis list: the site file's, or one axis for the
// section's min and max; nil when neither is set.
func (sp Spec) lcardsAxes() []any {
	if len(sp.Axes) == 0 {
		return nil
	}
	if len(sp.Axes) == 1 && sp.Axes[0].ID == "" {
		a := sp.Axes[0]
		if a.Min == nil && a.Max == nil && a.Decimals == nil {
			return nil
		}
		a.ID = "y"
		return []any{a.lcards()}
	}
	var out []any
	for _, a := range sp.Axes {
		out = append(out, a.lcards())
	}
	return out
}

func (a Axis) lcards() map[string]any {
	m := map[string]any{"id": a.ID}
	if a.Hidden {
		m["show"] = false
	}
	if a.Opposite {
		m["opposite"] = true
	}
	setPtr(m, "min", a.Min)
	setPtr(m, "max", a.Max)
	if a.Decimals != nil {
		m["decimals"] = *a.Decimals
	}
	return m
}

func (s Series) lcards() map[string]any {
	m := map[string]any{"entity": s.Entity}
	set := func(k, v string) {
		if v != "" {
			m[k] = v
		}
	}
	set("name", s.Label)
	set("unit", strings.TrimSpace(s.Unit)) // LCARdS puts a space before it
	set("type", s.Type)
	set("curve", s.Curve)
	set("color", s.Color)
	set("yaxis_id", s.AxisID)
	if s.Decimals != nil {
		m["float_precision"] = *s.Decimals
	}
	setPtr(m, "stroke_width", s.StrokeWidth)
	setPtr(m, "stroke_dash", s.StrokeDash)
	setPtr(m, "opacity", s.Opacity)
	if s.Stats != nil {
		m["statistics"] = map[string]any{"type": s.Stats.Type, "period": s.Stats.Period}
	}
	if g := s.Group; g != nil {
		m["group_by"] = map[string]any{"duration": g.Duration.Milliseconds(), "func": g.Func, "fill": g.Fill}
	}
	if s.MinDuration > 0 {
		m["min_duration"] = s.MinDuration.Milliseconds()
	}
	if len(s.Draw) > 0 {
		m["states"] = s.Draw
	}
	if len(s.Path) > 0 {
		m["path"] = s.Path
	}
	set("feeds", s.Feeds)
	set("part_of", s.PartOf)
	return m
}

func (b Band) lcards() map[string]any {
	m := map[string]any{"entity": b.Entity}
	if b.Attribute != "" {
		m["attribute"] = b.Attribute
	}
	if len(b.States) > 0 {
		m["states"] = b.States
	}
	if b.MinDuration > 0 {
		m["min_duration"] = b.MinDuration.Milliseconds()
	}
	switch {
	case b.Color != "":
		m["color"] = b.Color
	case len(b.Colors) > 0:
		m["color"] = b.Colors
	}
	setPtr(m, "opacity", b.Opacity)
	if b.Label {
		m["label"] = true
	}
	return m
}

func setPtr[T any](m map[string]any, k string, p *T) {
	if p != nil {
		m[k] = *p
	}
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}
