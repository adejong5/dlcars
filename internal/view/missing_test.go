package view

import "testing"

// A missing or unavailable value shows dashes in place of the number and
// keeps its name and unit, as the value would show them (lcars-spec A6);
// a value with no unit shows the dashes alone.
func TestMissingValueKeepsNameAndUnit(t *testing.T) {
	for _, raw := range []string{"", "unknown", "unavailable", "not a number"} {
		for _, known := range []bool{true, false} {
			if raw == "not a number" && !known {
				continue
			}
			bar := RenderBar(BarSpec{Label: "Download", Max: 1000, Unit: " Mb/s"}, raw, known)
			if bar.Label != "Download" || bar.Display != "---- Mb/s" {
				t.Errorf("bar %q known=%v = %+v, want Download ---- Mb/s", raw, known, bar)
			}
			mb := RenderMeterBlock(MeterSpec{Label: "Humidity", Max: 100, Unit: "%", Segments: 10}, raw, known)
			if mb.Label != "Humidity" || mb.Display != "----%" || mb.OK {
				t.Errorf("meter %q known=%v = %+v, want Humidity ----%%", raw, known, mb)
			}
			g := RenderGauge(GaugeSpec{Label: "Comfort", Max: 100, Unit: "°F"}, raw, known)
			if g.Label != "Comfort" || g.Display != "----°F" || g.OK {
				t.Errorf("gauge %q known=%v = %+v, want Comfort ----°F", raw, known, g)
			}
			ro := RenderReadout(ReadoutSpec{Label: "Power", Max: 100, Unit: "W"}, raw, known)
			if raw != "not a number" && (ro.Label != "Power" || ro.Value != Placeholder || ro.Unit != "W" || ro.OK) {
				t.Errorf("readout %q known=%v = %+v, want Power ---- W", raw, known, ro)
			}
			if raw == "not a number" {
				continue // a cell shows any state; only a missing one is dashes
			}
			tl := RenderTile(TileSpec{Label: "Ping", Unit: " ms", Format: Round}, raw, known)
			if tl.Label != "Ping" || tl.Value != "---- ms" || tl.OK {
				t.Errorf("cell %q known=%v = %+v, want Ping ---- ms", raw, known, tl)
			}
			plain := RenderTile(TileSpec{Label: "Mode"}, raw, known)
			if plain.Value != Placeholder {
				t.Errorf("cell with no unit %q known=%v = %q, want %q", raw, known, plain.Value, Placeholder)
			}
		}
	}
	// A weather alert whose entity is missing, unknown or unavailable is
	// dashes, never "No alerts", which is a reading.
	for _, in := range []WeatherIn{
		{HasAlert: true},
		{HasAlert: true, AlertKnown: true, AlertState: "unavailable"},
		{HasAlert: true, AlertKnown: true, AlertState: "unknown"},
	} {
		if a := alertOf(in); a.Word != Placeholder || !a.Missing || a.Level != 0 {
			t.Errorf("weather alert %+v = %+v, want ----", in, a)
		}
	}
	for _, st := range []string{"off", "none", "0", ""} {
		if a := alertOf(WeatherIn{HasAlert: true, AlertKnown: true, AlertState: st}); a.Word != "No alerts" || a.Missing {
			t.Errorf("weather alert %q = %+v, want No alerts", st, a)
		}
	}
}
