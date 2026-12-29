package render

import (
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/view"
)

// A cap is half a circle (lcars-spec G6): the rounded ends of bars,
// pills, a readout's caps and a meter's segments take a radius of
// 100vmax, which the browser clamps to half the part's height at any
// size. A meter is drawn as boxes, not as an SVG stretched to its box,
// which would draw its ends as half ellipses.
func TestCapsAreHalfCircles(t *testing.T) {
	caps := map[string]bool{
		".bar-track": false, ".bar-fill": false, // a bar's track and fill
		".level-meter > i": false,                    // a meter's segments
		".ro-cap":          false, ".ro-unit": false, // a readout's ends
		".wx-alert-bar":                       false,
		".dash-live .pillbox > .pill.round-l": false,
	}
	for _, file := range []string{"lcars.compat.css", "components.compat.css"} {
		for _, r := range cssRules(t, file) {
			for _, sel := range strings.Split(r[0], ",") {
				sel = strings.TrimSpace(sel)
				if _, ok := caps[sel]; ok && strings.Contains(r[1], "radius") {
					caps[sel] = strings.Contains(r[1], "100vmax")
				}
			}
		}
	}
	for sel, ok := range caps {
		if !ok {
			t.Errorf("%s: its ends aren't half circles (border-radius 100vmax)", sel)
		}
	}
	r, err := New(false)
	if err != nil {
		t.Fatal(err)
	}
	m, err := r.FragmentHTML("level-meter", view.RenderMeter(60, 0, 100, 10, 2, view.EvenColors([]string{"var(--level-low)", "var(--level-high)"}, 0, 100)))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m, "<svg") || strings.Count(m, "<i") != 10 || strings.Count(m, `<i style="background-color:`) != 6 {
		t.Errorf("a meter of 10 segments, 6 lit: %s", m)
	}
}
