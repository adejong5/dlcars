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
	for _, raw := range []string{"", "unknown", "unavailable", "abc"} {
		ro := RenderReadout(sp, raw, true)
		if ro.OK || ro.Value != Placeholder {
			t.Fatalf("RenderReadout(%q) = %+v, want placeholder", raw, ro)
		}
		if ro.Color != "var(--ice)" {
			t.Fatalf("unavailable color = %q, want the first stop", ro.Color)
		}
	}
	if ro := RenderReadout(sp, "50", false); ro.OK {
		t.Fatalf("unknown entity should not be OK: %+v", ro)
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
