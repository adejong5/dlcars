package view

import (
	"math"
	"strconv"
	"strings"
)

// Readout is one horizontal instrument line: a left cap, the entity label on
// the bar color, the state as large text on a black cutout (the text-bar
// treatment), a color-coded chip, and a pill end cap carrying the unit.
type Readout struct {
	Label string
	Short string // its short form, drawn in place of Label; "" none
	Value string // formatted number or state word (the unit lives in the end cap)
	Word  bool   // Value is one of the item's state words, drawn in capitals
	Unit  string
	Frac  float64 // value position in [Min,Max], clamped 0..1
	Color string  // coded color for the value and chip; "" the section's
	OK    bool    // false when the state is missing/unavailable: the value and chip take the unavailable colors
	// Waiting: a text shows a Jinja2 template's own text, for want of a result: dimmed.
	Waiting bool
}

// ReadoutSpec describes how to present one entity as a Readout.
type ReadoutSpec struct {
	Label    string
	Short    string // its short form, drawn in place of Label; "" none
	Min, Max float64
	Unit     string
	Decimals int
	Colors   []ColorStep // coded colors by value, as a meter's; none: the section's color
	// States are words for states, as a cell's: { on: MOTION, off: CLEAR }.
	States map[string]string
}

// RenderReadout builds a Readout from a raw state string. Pure.
//
// A number shows with its color by value (Colors). Any other state shows
// as StateText words it, or its word in States, in the theme's on or off
// color for on and off, else the section's; the unit stays. Unknown,
// unavailable or missing is the placeholder.
func RenderReadout(sp ReadoutSpec, raw string, known bool) Readout {
	ro := Readout{Label: sp.Label, Short: sp.Short, Unit: sp.Unit, Value: Placeholder}
	s := strings.TrimSpace(raw)
	if !known || unavailable(s) {
		return ro
	}
	if len(sp.Colors) > 0 {
		ro.Color = ColorAt(sp.Colors, sp.Min)
	}
	ro.OK = true
	f, num := Num(s)
	if !num {
		ro.Value = StateText(s)
		switch s {
		case "on":
			ro.Color = "var(--active-color)"
		case "off":
			ro.Color = "var(--inactive-color)"
		default:
			ro.Color = ""
		}
	} else {
		frac := 0.0
		if sp.Max > sp.Min {
			frac = (f - sp.Min) / (sp.Max - sp.Min)
		}
		ro.Frac = math.Max(0, math.Min(1, frac))
		ro.Value = strconv.FormatFloat(f, 'f', sp.Decimals, 64)
		if sp.Max > sp.Min {
			f = sp.Min + ro.Frac*(sp.Max-sp.Min) // its color within the range
		}
		if len(sp.Colors) > 0 {
			ro.Color = ColorAt(sp.Colors, f)
		}
	}
	if w, ok := sp.States[s]; ok {
		ro.Value, ro.Word = w, true
	}
	return ro
}

// Widest is how wide sp's widest value is, in ch of the value's font (the
// width of its 0): its longest word for a state, or its widest number in
// its range, and at least the placeholder. A word Home Assistant gives
// that sp doesn't (a zone's name) can be wider.
func (sp ReadoutSpec) Widest() float64 {
	n := textCh(Placeholder)
	for _, w := range sp.States {
		n = math.Max(n, textCh(w))
	}
	if sp.Max > sp.Min {
		for _, f := range []float64{sp.Min, sp.Max} {
			n = math.Max(n, textCh(strconv.FormatFloat(f, 'f', sp.Decimals, 64)))
		}
	}
	return n
}

// textCh is about how wide s is in ch, in LCARS's condensed font: a letter
// or digit takes about one, M and W nearly one and a half (measured in
// Antonio, the readouts' font, rounding up).
func textCh(s string) float64 {
	n := 0.0
	for _, r := range s {
		switch r {
		case 'M', 'W', 'm', 'w':
			n += 1.45
		default:
			n++
		}
	}
	return n
}

// StateText is a state as words: Home Assistant's state value with its
// underscores as spaces (not_home is "not home", above_horizon "above
// horizon").
func StateText(state string) string { return strings.ReplaceAll(state, "_", " ") }
