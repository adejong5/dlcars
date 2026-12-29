package view

import "testing"

func TestRenderReadout(t *testing.T) {
	sp := ReadoutSpec{Label: "Deck 2", Min: 50, Max: 90, Unit: "°F", Decimals: 0,
		Colors: EvenColors([]string{"var(--ice)", "var(--gold)", "var(--mars)"}, 50, 90)}

	mid := RenderReadout(sp, "70", true)
	if !mid.OK || mid.Frac != 0.5 {
		t.Fatalf("mid frac = %v ok=%v, want 0.5", mid.Frac, mid.OK)
	}
	if mid.Value != "70" || mid.Unit != "°F" {
		t.Fatalf("value/unit = %q %q, want 70 °F", mid.Value, mid.Unit)
	}
	if mid.Color != "var(--gold)" {
		t.Fatalf("mid color = %q, want the middle stop", mid.Color)
	}

	// clamped ends pick the outer stops
	if ro := RenderReadout(sp, "40", true); ro.Frac != 0 || ro.Color != "var(--ice)" {
		t.Fatalf("below-min = %+v, want frac 0 / first stop", ro)
	}
	if ro := RenderReadout(sp, "120", true); ro.Frac != 1 || ro.Color != "var(--mars)" {
		t.Fatalf("above-max = %+v, want frac 1 / last stop", ro)
	}
}

func TestRenderReadoutUnavailable(t *testing.T) {
	sp := ReadoutSpec{Label: "X", Min: 0, Max: 100, Unit: "%",
		Colors: EvenColors([]string{"var(--ice)", "var(--mars)"}, 0, 100)}
	for _, raw := range []string{"", "unknown", "unavailable"} {
		ro := RenderReadout(sp, raw, true)
		if ro.OK || ro.Value != Placeholder {
			t.Fatalf("RenderReadout(%q) = %+v, want placeholder", raw, ro)
		}
		if ro.Color != "" {
			t.Fatalf("unavailable color = %q, want none: the unavailable color, not a level's", ro.Color)
		}
	}
	if ro := RenderReadout(sp, "50", false); ro.OK {
		t.Fatalf("unknown entity should not be OK: %+v", ro)
	}
}

// A state that isn't a number shows as it is, or as its word: on and off in
// the theme's on and off colors, anything else in the section's.
func TestRenderReadoutStates(t *testing.T) {
	sp := ReadoutSpec{Label: "Motion", States: map[string]string{"on": "Motion", "off": "Clear"}}
	for raw, want := range map[string]Readout{
		"on":       {Label: "Motion", Value: "Motion", Word: true, Color: "var(--active-color)", OK: true},
		"off":      {Label: "Motion", Value: "Clear", Word: true, Color: "var(--inactive-color)", OK: true},
		"home":     {Label: "Motion", Value: "home", OK: true},
		"not_home": {Label: "Motion", Value: "not home", OK: true},
		"12.6":     {Label: "Motion", Value: "13", OK: true},
		"":         {Label: "Motion", Value: Placeholder},
		"bogus ":   {Label: "Motion", Value: "bogus", OK: true},
	} {
		if got := RenderReadout(sp, raw, true); got != want {
			t.Errorf("%q: %+v, want %+v", raw, got, want)
		}
	}
	// With colors by value, a state that isn't a number keeps the section's.
	ranged := ReadoutSpec{Label: "X", Min: 0, Max: 100, Colors: EvenColors([]string{"var(--ice)", "var(--mars)"}, 0, 100)}
	if got := RenderReadout(ranged, "abc", true); got.Value != "abc" || got.Color != "" || !got.OK {
		t.Errorf("abc on a ranged readout: %+v", got)
	}
}

func TestColorSteps(t *testing.T) {
	// Home Assistant's gauge segments: each color from its value up.
	steps := []ColorStep{{From: 0, Color: "green"}, {From: 45, Color: "yellow"}, {From: 85, Color: "red"}}
	for v, want := range map[float64]string{-5: "green", 0: "green", 44.9: "green", 45: "yellow", 84: "yellow", 85: "red", 200: "red"} {
		if got := ColorAt(steps, v); got != want {
			t.Errorf("ColorAt(%v) = %q, want %q", v, got, want)
		}
	}
	if ColorAt(nil, 1) != "" {
		t.Error("no steps should give no color")
	}
	// Even colors switch at the midpoints: 0–25 a, 25–75 b, 75–100 c.
	even := EvenColors([]string{"a", "b", "c"}, 0, 100)
	for v, want := range map[float64]string{0: "a", 24.9: "a", 25: "b", 74.9: "b", 75: "c", 100: "c"} {
		if got := ColorAt(even, v); got != want {
			t.Errorf("even ColorAt(%v) = %q, want %q", v, got, want)
		}
	}
}

// Widest is the widest value a readout can show, in ch: a word for a
// state, or a number at either end of its range with its decimals; the
// placeholder at least. M and W are wider than the rest.
func TestReadoutWidest(t *testing.T) {
	for _, c := range []struct {
		sp   ReadoutSpec
		want float64
	}{
		{ReadoutSpec{}, 4},
		{ReadoutSpec{States: map[string]string{"on": "OCCUPIED", "off": "EMPTY"}}, 8},
		{ReadoutSpec{States: map[string]string{"on": "MOTION", "off": "CLEAR"}}, 6.45},
		{ReadoutSpec{States: map[string]string{"on": "ÜBER"}}, 4},
		{ReadoutSpec{Min: 0, Max: 100000}, 6},
		{ReadoutSpec{Min: -40, Max: 50, Decimals: 2}, 6},
		{ReadoutSpec{Min: 0, Max: 9}, 4},
	} {
		if got := c.sp.Widest(); got != c.want {
			t.Errorf("%+v: %g, want %g", c.sp, got, c.want)
		}
	}
}
