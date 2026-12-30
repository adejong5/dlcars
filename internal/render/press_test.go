package render

import (
	"strings"
	"testing"
)

// A press shows at once (lcars-spec M9): every pressable part has an
// :active rule that darkens it, and no :hover rule, which a touch screen
// keeps after a tap, masks it: each :hover filter has an :active rule for
// the same selector after it in the same stylesheet, so it wins.
func TestPressShows(t *testing.T) {
	pressable := map[string]bool{
		"a": false, "button": false, // links and buttons of every kind
		"a.block": false, "a.home": false, // the frame's page blocks and home block
		".btn":                        false, // controls' buttons
		".dash-live .pill-toggle":     false, // controls' pills
		".site-sidebar a.side-button": false, // panels' page links and buttons
		".site-sidebar .side-toggle":  false, // panels' controls
		".confirm-buttons button":     false,
	}
	for _, file := range []string{"lcars.compat.css", "components.compat.css"} {
		hovers := map[string]bool{}
		for _, r := range cssRules(t, file) {
			for _, sel := range strings.Split(r[0], ",") {
				sel = strings.TrimSpace(sel)
				if base, ok := strings.CutSuffix(sel, ":hover"); ok && strings.Contains(r[1], "filter") {
					hovers[base] = true
				}
				if base, ok := strings.CutSuffix(sel, ":active"); ok && strings.Contains(r[1], "filter: brightness(8") {
					delete(hovers, base)
					if _, ok := pressable[base]; ok {
						pressable[base] = true
					}
				}
			}
		}
		for base := range hovers {
			t.Errorf("%s: %s:hover changes its filter, and no :active rule after it shows a press", file, base)
		}
	}
	for sel, ok := range pressable {
		if !ok {
			t.Errorf("%s has no :active rule that darkens it", sel)
		}
	}
}
