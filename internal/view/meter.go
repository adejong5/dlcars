package view

import (
	"math"
	"strconv"
)

// Meter is the precomputed geometry for a level meter: a vertical stack of
// pill segments that light from the bottom up, each colored by its height in
// the scale. Geometry is computed here so the template just draws it.
type Meter struct {
	VW, VH float64
	RectW  float64
	Segs   []MeterSeg
}

// MeterSeg is one pill segment. Lit segments carry their own solid color (the
// color step for the value at their height): an SVG gradient would need a
// url(#id) reference, which <base href> re-roots and breaks on every page
// that isn't the base.
type MeterSeg struct {
	Y, H, R float64
	Lit     bool
	Color   string
}

// MeterSpec describes how to present one entity as a labeled segmented meter.
type MeterSpec struct {
	Label    string
	Short    string // its short form, drawn in place of Label; "" none
	Min, Max float64
	Unit     string
	Decimals int
	Segments int
	Colors   []ColorStep // colors by value
}

// MeterBlock is a Meter plus its readout — the model for the meter-block
// fragment (segmented gauge + value + label).
type MeterBlock struct {
	Meter   Meter
	Label   string
	Short   string // its short form, drawn in place of Label; "" none
	Display string
	OK      bool
	// Waiting: a text shows a Jinja2 template's own text, for want of a result: dimmed.
	Waiting bool
}

// RenderMeterBlock builds a MeterBlock from a raw state string. Pure.
func RenderMeterBlock(sp MeterSpec, raw string, known bool) MeterBlock {
	f, ok := Num(raw)
	if !known || !ok {
		return MeterBlock{Meter: RenderMeter(sp.Min, sp.Min, sp.Max, sp.Segments, 3, sp.Colors), Label: sp.Label, Short: sp.Short, Display: Placeholder + sp.Unit}
	}
	disp := strconv.FormatFloat(f, 'f', sp.Decimals, 64) + sp.Unit
	return MeterBlock{Meter: RenderMeter(f, sp.Min, sp.Max, sp.Segments, 3, sp.Colors), Label: sp.Label, Short: sp.Short, Display: disp, OK: true}
}

// RenderMeter computes a Meter for value within [min,max], with the given
// segment count, inter-segment gap, and colors: each segment takes the
// color for the value at its height.
func RenderMeter(value, min, max float64, segments, gap int, colors []ColorStep) Meter {
	const vw, vh = 40.0, 280.0

	frac := 0.0
	if max > min {
		frac = (value - min) / (max - min)
	}
	if frac < 0 {
		frac = 0
	} else if frac > 1 {
		frac = 1
	}
	lit := int(frac*float64(segments) + 0.5) // round to nearest segment

	segH := (vh - float64(segments-1)*float64(gap)) / float64(segments)
	r := segH / 2
	segs := make([]MeterSeg, segments)
	for i := 0; i < segments; i++ {
		fromBottom := segments - 1 - i
		pos := 0.0
		if segments > 1 {
			pos = float64(fromBottom) / float64(segments-1)
		}
		color := ColorAt(colors, min+pos*(max-min))
		segs[i] = MeterSeg{Y: float64(i) * (segH + float64(gap)), H: segH, R: r, Lit: fromBottom < lit, Color: color}
	}

	return Meter{VW: vw, VH: vh, RectW: vw - 4, Segs: segs}
}

// ColorStep is a color from a value up, as in a segment of Home Assistant's
// gauge card: the color applies from From to the next step's From.
type ColorStep struct {
	From  float64
	Color string
}

// ColorAt is the color for a value: the last step (in order of From) it
// reaches, or the first step's below them all; "" with no steps.
func ColorAt(steps []ColorStep, v float64) string {
	if len(steps) == 0 {
		return ""
	}
	c := steps[0].Color
	for _, s := range steps {
		if v >= s.From {
			c = s.Color
		}
	}
	return c
}

// EvenColors spreads colors evenly over min to max, low to high: each takes
// over at the midpoint between its value and the one below's.
func EvenColors(colors []string, min, max float64) []ColorStep {
	steps := make([]ColorStep, len(colors))
	for i, c := range colors {
		steps[i] = ColorStep{From: math.Inf(-1), Color: c}
		if i > 0 {
			steps[i].From = min + (float64(i)-0.5)/float64(len(colors)-1)*(max-min)
		}
	}
	return steps
}
