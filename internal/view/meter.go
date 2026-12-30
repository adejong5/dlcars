package view

import (
	"math"
	"strconv"
)

// Meter is a level meter: a vertical stack of pill segments, Gap px
// apart, that light from the bottom up, each colored by its height in the
// scale. The page draws each segment as a box whose ends are half circles
// of its height, at any size the stylesheet gives the meter.
type Meter struct {
	Gap  int
	Segs []MeterSeg
}

// MeterSeg is one segment, top first. Lit segments carry their own solid
// color (the color step for the value at their height): the stylesheet
// colors the rest as empty.
type MeterSeg struct {
	Lit   bool
	Color string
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
		return MeterBlock{Meter: RenderMeter(sp.Min, sp.Min, sp.Max, sp.Segments, 2, sp.Colors), Label: sp.Label, Short: sp.Short, Display: Placeholder + sp.Unit}
	}
	disp := strconv.FormatFloat(f, 'f', sp.Decimals, 64) + sp.Unit
	return MeterBlock{Meter: RenderMeter(f, sp.Min, sp.Max, sp.Segments, 2, sp.Colors), Label: sp.Label, Short: sp.Short, Display: disp, OK: true}
}

// RenderMeter computes a Meter for value within [min,max], with the given
// segment count, gap between segments in px, and colors: each segment
// takes the color for the value at its height.
func RenderMeter(value, min, max float64, segments, gap int, colors []ColorStep) Meter {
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

	segs := make([]MeterSeg, segments)
	for i := 0; i < segments; i++ {
		fromBottom := segments - 1 - i
		pos := 0.0
		if segments > 1 {
			pos = float64(fromBottom) / float64(segments-1)
		}
		segs[i] = MeterSeg{Lit: fromBottom < lit, Color: ColorAt(colors, min+pos*(max-min))}
	}
	return Meter{Gap: gap, Segs: segs}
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
