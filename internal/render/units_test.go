package render

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// cssRules are a stylesheet's rules, comments removed: each selector list
// and its declarations, the rules inside an @media block included.
func cssRules(t *testing.T, name string) [][2]string {
	t.Helper()
	b, err := fs.ReadFile(staticFS, "static/"+name)
	if err != nil {
		t.Fatal(err)
	}
	s := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
	var rules [][2]string
	for _, m := range regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(s, -1) {
		sel := strings.TrimSpace(m[1])
		if i := strings.LastIndex(sel, "{"); i >= 0 {
			sel = strings.TrimSpace(sel[i+1:])
		}
		rules = append(rules, [2]string{sel, m[2]})
	}
	return rules
}

// Units keep their written case (lcars-spec T9): no element that holds a
// unit, or a value with its unit, is drawn in capitals, nor any element
// around one; a state word's unit, inside a word drawn in capitals, is
// set back to its own case.
func TestUnitsKeepTheirCase(t *testing.T) {
	// The last part of a selector that names an element holding a unit,
	// or holding one inside it.
	units := regexp.MustCompile(`(^|[\s>+~])(\.ro-unit|\.ro-value|\.val-unit|\.val|\.meter-value|\.meter-block|\.bar-value|\.bar-row|\.bar-chart|\.readout|\.readout-stack|\.pill-gauge|\.pill-gauge \.text|\.wx-pill|\.wx-pills|\.wx-gauges|\.wx-g-body|\.chart\S*)$`)
	unitNone := false
	for _, file := range []string{"lcars.compat.css", "components.compat.css"} {
		for _, r := range cssRules(t, file) {
			upper := strings.Contains(r[1], "uppercase")
			for _, sel := range strings.Split(r[0], ",") {
				sel = strings.TrimSpace(sel)
				if upper && units.MatchString(sel) {
					t.Errorf("%s: %q draws a unit in capitals", file, sel)
				}
				if sel == ".val-word .val-unit" && strings.Contains(r[1], "text-transform: none") {
					unitNone = true
				}
			}
		}
	}
	themes, err := fs.Glob(staticFS, "static/*.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range themes {
		file := strings.TrimPrefix(path, "static/")
		if file == "lcars.compat.css" || file == "components.compat.css" {
			continue
		}
		for _, r := range cssRules(t, file) {
			if strings.Contains(r[1], "uppercase") {
				t.Errorf("%s: %q is drawn in capitals: themes leave text's case to the stylesheets", file, r[0])
			}
		}
	}
	if !unitNone {
		t.Error("a state word's unit (.val-word .val-unit) isn't set back to its own case")
	}
}
