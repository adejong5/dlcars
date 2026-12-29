package view

import (
	"math"
	"strconv"
)

// Bar is one horizontal bar in a bar chart: a value as a fraction of a max, with
// a formatted readout and a fill color.
type Bar struct {
	Label   string
	Short   string  // its short form, drawn in place of Label; "" none
	Display string  // formatted value + unit, or Placeholder + unit
	Frac    float64 // value / max, clamped to 0..1
	Color   string  // CSS color for the fill
	// Waiting: a text shows a Jinja2 template's own text, for want of a result: dimmed.
	Waiting bool
}

// BarSpec describes how to present one entity as a Bar.
type BarSpec struct {
	Label    string
	Short    string // its short form, drawn in place of Label; "" none
	Max      float64
	Unit     string
	Decimals int
	Color    string
}

// RenderBar builds a Bar from a raw state string. Pure.
func RenderBar(sp BarSpec, raw string, known bool) Bar {
	f, ok := Num(raw)
	if !known || !ok {
		return Bar{Label: sp.Label, Short: sp.Short, Display: Placeholder + sp.Unit, Color: sp.Color}
	}
	frac := 0.0
	if sp.Max > 0 {
		frac = math.Min(1, math.Max(0, f/sp.Max))
	}
	return Bar{
		Label:   sp.Label,
		Short:   sp.Short,
		Display: strconv.FormatFloat(f, 'f', sp.Decimals, 64) + sp.Unit,
		Frac:    frac,
		Color:   sp.Color,
	}
}
