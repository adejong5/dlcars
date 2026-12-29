package site

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/adejong5/dlcars/internal/render"
)

// designWarnings are the LCARS specification's rules a site file can be
// seen to miss without Home Assistant (docs/site-file/README.md, Design
// warnings), each message ending with the rule's id. They look only for
// what is clearly a miss: a warning that is often wrong would teach people
// to skip them.
func designWarnings(f *fileYAML, s *Site) []Problem {
	var ps []Problem
	warn := func(line int, rule, format string, a ...any) {
		ps = append(ps, Problem{line, fmt.Sprintf(format, a...) + " (lcars-spec " + rule + ")"})
	}

	// N2: a press that is hard to undo or affects safety asks first.
	for _, c := range s.Controls {
		if c.Confirm != nil {
			continue
		}
		if what := dangerous(c); what != "" {
			warn(c.Line, "N2", "control %q %s without asking first: add confirmation: true to its tap_action", c.ID, what)
		}
	}

	// C8: a control's own text color reaches 4.5:1 on its own color.
	for _, c := range s.Controls {
		for _, st := range []struct {
			name        string
			color, text string
		}{
			{"on", c.Look.Color.Active, c.Look.Text.Active},
			{"off", c.Look.Color.Inactive, c.Look.Text.Inactive},
		} {
			bg, ok1 := concreteLuminance(st.color)
			fg, ok2 := concreteLuminance(st.text)
			if !ok1 || !ok2 {
				continue
			}
			if r := contrastRatio(bg, fg); r < 4.5 {
				better := "black"
				if contrastRatio(bg, 1) > contrastRatio(bg, 0) {
					better = "white"
				}
				warn(c.Line, "C8", "control %q: its text_color %s on its color %s is %.1f:1 when %s, and a control's text needs 4.5:1: %s reads on it",
					c.ID, colorName(st.text), colorName(st.color), math.Floor(r*10)/10, st.name, better)
			}
		}
	}

	// X5: names, titles and states words are written in their own case;
	// the screen draws capitals.
	shouting := func(line int, what, name string) {
		if allCaps(name) {
			warn(line, "X5", "%s %q is written in capitals: write it as it is said, acronyms in capitals, and the screen draws it in capitals", what, name)
		}
	}
	words := func(line int, states map[string]string) {
		for _, k := range sortedKeys(states) {
			shouting(line, "the states word", states[k])
		}
	}
	shouting(at(f.keys, "title", f.line), "the site title", f.Title)
	for _, id := range f.Presets.Keys {
		pr := f.Presets.Vals[id]
		if pr.Name != nil {
			shouting(at(pr.keys, "name", pr.line), "preset "+strconv.Quote(id)+"'s name", *pr.Name)
		}
		words(at(pr.keys, "states", pr.line), pr.States)
	}
	for _, id := range f.Controls.Keys {
		c := f.Controls.Vals[id]
		shouting(at(c.keys, "name", c.line), "control "+strconv.Quote(id)+"'s name", c.Name)
	}
	// P3: alert and level colors aren't decoration. A section's color is
	// its frame's or its readout shell's, and a label's or page link's is
	// its own: none of them shows a state.
	decoration := func(line int, what, color string) {
		if c := strings.TrimSpace(color); stateColor(c) {
			warn(line, "P3", "%s has color %s, which tells a level or an alert, on what shows neither: give it another color, such as lilac, or leave color out", what, c)
		}
	}
	sections := func(secs []sectionYAML) {
		for _, sec := range secs {
			name := "a " + sec.Type + " section"
			if sec.Heading != "" {
				name = "section " + strconv.Quote(sec.Heading)
			}
			decoration(at(sec.keys, "color", sec.line), name, sec.Color)
			for _, it := range sec.Items {
				if it.Name != nil {
					shouting(at(it.keys, "name", it.line), "the item name", *it.Name)
				}
				words(at(it.keys, "states", it.line), it.States)
			}
			for _, src := range sec.Sources {
				words(at(src.keys, "states", src.line), src.States.words)
			}
		}
	}
	buttons := func(bs []buttonYAML) {
		for _, bt := range bs {
			if bt.Name != nil {
				shouting(at(bt.keys, "name", bt.line), "the button name", *bt.Name)
			}
			words(at(bt.keys, "states", bt.line), bt.States)
			if bt.Control == "" && bt.Entity == "" && bt.Color != nil {
				what := "a label"
				if bt.TapAction != nil {
					what = "a page link"
				}
				if bt.Name != nil {
					what += " " + strconv.Quote(*bt.Name)
				}
				for _, c := range []*string{bt.Color.one, bt.Color.Active, bt.Color.Inactive} {
					if c != nil && stateColor(strings.TrimSpace(*c)) {
						decoration(at(bt.keys, "color", bt.line), what, *c)
						break
					}
				}
			}
		}
	}
	for _, pn := range f.Panels {
		sections(pn.Sections)
		buttons(pn.Buttons)
	}
	buttons(f.Sidebar)
	for _, p := range f.Pages {
		shouting(at(p.keys, "title", p.line), "the page title", p.Title)
		shouting(at(p.keys, "banner", p.line), "the banner", p.Banner)
		for _, col := range p.Columns {
			sections(col.Sections)
		}
		// I3: one to four quick controls.
		if n := len(p.QuickActions); n > 4 {
			warn(at(p.keys, "quick_actions", p.line), "I3", "page %q has %d quick_actions: keep the one to four used most there, and the rest in a controls section", pageName(p), n)
		}
	}

	// Y4: in a sidebar, page links and controls are kept apart by a block.
	for _, bs := range s.Buttons() {
		for i := 1; i < len(bs); i++ {
			a, b := bs[i-1], bs[i]
			if isLink(a) && b.Control != "" || a.Control != "" && isLink(b) {
				warn(b.Line, "Y4", "a page link and a control touch in the sidebar: keep the links together and the controls together, with a block between them, such as { name: 47-0251 }")
			}
		}
	}
	return ps
}

func isLink(b Button) bool { return b.Page != "" || b.Nav }

// stateColor reports whether a color, as the site file writes it, is one
// that tells a level or an alert: mars, the high level's color unless a
// theme sets its own, red, or a level's variable. The other default level
// colors, ice and gold, are frame colors too, so they don't warn.
func stateColor(c string) bool {
	switch c {
	case "mars", "red", "var(--mars)", "var(--red)",
		"var(--level-low)", "var(--level-mid)", "var(--level-high)":
		return true
	}
	return false
}

func pageName(p pageYAML) string {
	if p.Path != "" {
		return p.Path
	}
	return p.Title
}

// dangerous says what a control's press does that is hard to undo or
// affects safety, or "": it unlocks or toggles a lock, toggles or disarms
// an alarm panel, or opens or toggles a cover whose entity id says it is a
// garage door or a gate. A templated call isn't known until it is pressed.
func dangerous(c Control) string {
	switch c.Press {
	case PressToggle:
		if IsMirror(c.Entity) {
			return ""
		}
		switch d := domain(c.Entity); {
		case d == "lock":
			return "locks and unlocks " + c.Entity
		case d == "alarm_control_panel":
			return "arms and disarms " + c.Entity
		case d == "cover" && garageOrGate(c.Entity):
			return "opens and closes " + c.Entity
		}
	case PressAction:
		svc := c.Domain + "." + c.Service
		switch svc {
		case "lock.unlock", "lock.open", "alarm_control_panel.alarm_disarm":
			return "calls " + svc
		case "cover.open_cover", "cover.toggle":
			for _, id := range append([]string{c.Entity}, targetEntities(c.Target)...) {
				if domain(id) == "cover" && garageOrGate(id) {
					return "calls " + svc + " on " + id
				}
			}
		}
	}
	return ""
}

var garageRe = regexp.MustCompile(`[._](garage|gate(_|$))`)

// garageOrGate reports whether an entity id names a garage door or a gate.
func garageOrGate(id string) bool { return garageRe.MatchString(id) }

func targetEntities(t map[string]any) []string {
	switch v := t["entity_id"].(type) {
	case []string:
		return v
	case string:
		return []string{v}
	}
	return nil
}

var (
	letterWordRe = regexp.MustCompile(`\pL+`)
	rgbRe        = regexp.MustCompile(`^rgb\(\s*(\d+)\s*,\s*(\d+)\s*,\s*(\d+)\s*\)$`)
)

// allCaps reports whether a name is written all in capitals and has a word
// of five letters or more, which is no acronym or code: ALL CLEAR, but not
// HVAC, WAN 2 or NCC-1701.
func allCaps(name string) bool {
	if strings.ToUpper(name) != name || strings.ToLower(name) == name {
		return false
	}
	for _, w := range letterWordRe.FindAllString(name, -1) {
		if len([]rune(w)) >= 5 {
			return true
		}
	}
	return false
}

// concreteLuminance is a resolved color's relative luminance, when it is
// one the site file fixes: #hex, rgb(), black, white or a palette name,
// which no theme changes. A theme's variable, a translucent color or
// another name isn't known before the page draws it.
func concreteLuminance(css string) (float64, bool) {
	css = strings.TrimSpace(css)
	switch {
	case css == "black":
		return 0, true
	case css == "white":
		return 1, true
	case strings.HasPrefix(css, "var(--") && strings.HasSuffix(css, ")") && contains(Palette, css[6:len(css)-1]):
		css = render.ThemeVars("")["--"+css[6:len(css)-1]]
	}
	if m := rgbRe.FindStringSubmatch(css); m != nil {
		var c [3]int
		for i := range c {
			c[i], _ = strconv.Atoi(m[i+1])
			if c[i] > 255 {
				return 0, false
			}
		}
		return relLuminance(c[0], c[1], c[2]), true
	}
	if !hexRe.MatchString(css) || (len(css) != 4 && len(css) != 7) {
		return 0, false
	}
	h := css[1:]
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return 0, false
	}
	return relLuminance(int(n>>16), int(n>>8&0xff), int(n&0xff)), true
}

// colorName is a resolved color as the site file wrote it: a palette name
// without its var().
func colorName(css string) string {
	if n, ok := strings.CutPrefix(css, "var(--"); ok && strings.HasSuffix(n, ")") && contains(Palette, n[:len(n)-1]) {
		return n[:len(n)-1]
	}
	return css
}

func relLuminance(r, g, b int) float64 {
	lin := func(v int) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrastRatio(a, b float64) float64 {
	if a < b {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}
