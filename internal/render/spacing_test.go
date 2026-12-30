package render

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Content clears the lower elbow's inner curve (lcars-spec S2), as in
// the show's panels: every rule that pads the content (main) starts it at
// --inner-curve both below the bar and out from the sidebar, whatever the
// screen size.
func TestContentClearsInnerCurve(t *testing.T) {
	files, err := filepath.Glob("static/*.css")
	if err != nil || len(files) == 0 {
		t.Fatal("no stylesheets", err)
	}
	rule := regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`)
	decl := regexp.MustCompile(`padding(-top|-left)?\s*:\s*([^;]+)`)
	comment := regexp.MustCompile(`(?s)/\*.*?\*/`)
	sides := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range rule.FindAllStringSubmatch(comment.ReplaceAllString(string(b), ""), -1) {
			if !selectsMain(m[1]) {
				continue
			}
			for _, d := range decl.FindAllStringSubmatch(m[2], -1) {
				vals := map[string]string{}
				switch d[1] {
				case "-top":
					vals["top"] = d[2]
				case "-left":
					vals["left"] = d[2]
				default:
					p := topFields(d[2])
					// top right bottom left, as the shorthand repeats them
					idx := map[int][2]int{1: {0, 0}, 2: {0, 1}, 3: {0, 1}, 4: {0, 3}}[len(p)]
					vals["top"], vals["left"] = p[idx[0]], p[idx[1]]
				}
				for side, v := range vals {
					sides++
					if !strings.Contains(v, "var(--inner-curve)") {
						t.Errorf("%s: %s{ padding%s: %s }: the content's %s doesn't clear --inner-curve", filepath.Base(f), strings.TrimSpace(m[1]), d[1], d[2], side)
					}
				}
			}
		}
	}
	if sides < 2 {
		t.Fatal("no rule pads main")
	}
}

// selectsMain reports whether a selector list selects the content element
// itself.
func selectsMain(sel string) bool {
	for _, s := range strings.Split(sel, ",") {
		f := strings.Fields(s)
		if len(f) > 0 && f[len(f)-1] == "main" {
			return true
		}
	}
	return false
}

// topFields splits a CSS value at the spaces outside parentheses.
func topFields(v string) []string {
	var parts []string
	depth, start := 0, -1
	for i, r := range v + " " {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case r == ' ' && depth == 0:
			if start >= 0 {
				parts = append(parts, v[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	return parts
}

// A section's heading sits as far from its content as from the section
// above: the gap under a bar heading is the gap between sections.
func TestHeadingGapsMatch(t *testing.T) {
	b, err := os.ReadFile("static/components.compat.css")
	if err != nil {
		t.Fatal(err)
	}
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
	for sel, want := range map[string]string{
		".dash-sec": "var(--gap-layout)",
		".dash-live .dash-sec:not(.bezel-box) > .text-bar": "var(--gap-layout)",
	} {
		m := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(sel) + `\s*\{[^}]*margin-bottom:\s*([^;]+);`).FindStringSubmatch(css)
		if m == nil {
			t.Errorf("no margin-bottom for %s", sel)
		} else if m[1] != want {
			t.Errorf("%s { margin-bottom: %s }, want %s", sel, m[1], want)
		}
	}
}
