package render

import (
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"
	"sync"
)

// MinContrast is the contrast a usable control's text needs on its fill
// (lcars-spec C8): 4.5:1.
const MinContrast = 4.5

// Palette is the theme's color vocabulary: each name is a --<name> variable
// and a font-/background-/button-/bullet- utility class family in
// lcars.compat.css. A site file may write a palette name wherever it takes
// a color (site.Palette).
var Palette = []string{
	"african-violet", "almond", "almond-creme", "blue", "bluey", "butterscotch",
	"gold", "golden-orange", "gray", "green", "ice", "lilac", "lima-bean",
	"magenta", "mars", "moonlit-violet", "orange", "peach", "red", "sky",
	"space-white", "sunflower", "tomato", "violet-creme",
}

// TextFills are the fills, besides the theme's own pairs of a fill and its
// text, that text sits on and whose text the stylesheets read from the
// fill's TextVar: the upper elbow (the site block), the lower elbow
// (blocks 03 and 09), the home block, the sidebar's blocks, the status
// pills, and the palette's colors, which a site file may give a control or
// a sidebar button (a button's text then reads var(--orange-text …)).
var TextFills = func() []string {
	fs := []string{"--elbow-upper", "--elbow-lower", "--home-fill", "--block-4-fill", "--block-5-fill",
		"--block-6-fill", "--block-7-fill", "--block-8-fill", "--block-10-fill"}
	for n := 1; n <= 6; n++ {
		fs = append(fs, fmt.Sprintf("--pill-%d-color", n))
	}
	for _, p := range Palette {
		fs = append(fs, "--"+p)
	}
	return fs
}()

// ThemeText is the text colors that make theme's text readable on its
// fills (TextFills, and the theme's own pairs): ReadableText's choice with
// no alert, wherever it differs from the theme's. The theme's own text
// stays where it reaches MinContrast; elsewhere black or white, whichever
// contrasts more. The fills keep the theme's colors.
func ThemeText(theme string) map[string]string {
	themeTextMu.Lock()
	defer themeTextMu.Unlock()
	if t, ok := themeText[theme]; ok {
		return t
	}
	vars := ThemeVars(theme)
	readable := map[string]string{}
	ReadableText(vars, readable, TextFills)
	for k, v := range readable {
		if vars[k] == v {
			delete(readable, k)
		}
	}
	themeText[theme] = readable
	return readable
}

var (
	themeTextMu sync.Mutex
	themeText   = map[string]map[string]string{}
)

// ThemeTextCSS is ThemeText as a stylesheet: the variables on the root
// element, which a page loads after its theme's stylesheets; empty where
// the theme's text reads everywhere.
func ThemeTextCSS(theme string) template.CSS {
	return RootCSS(ThemeText(theme))
}

// RootCSS is a stylesheet that sets vars on the root element, by name;
// empty for none.
func RootCSS(vars map[string]string) template.CSS {
	if len(vars) == 0 {
		return ""
	}
	names := make([]string, 0, len(vars))
	for n := range vars {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString(":root {")
	for _, n := range names {
		fmt.Fprintf(&b, " %s: %s;", n, vars[n])
	}
	b.WriteString(" }")
	return template.CSS(b.String())
}

// TextVar is the variable that holds the text color on a fill variable:
// --active-color's is --active-text, --block-4-fill's --block-4-text, and
// --orange's --orange-text.
func TextVar(fill string) string {
	for _, suffix := range []string{"-color", "-fill"} {
		if s, ok := strings.CutSuffix(fill, suffix); ok {
			return s + "-text"
		}
	}
	return fill + "-text"
}

// ReadableText adds to changed, the variables an alert recolors in a theme
// whose variables are vars (none, for the theme's own colors: ThemeText),
// the text colors that keep the text on fills readable. Each fill (fills, and every variable whose TextVar the theme
// has: --active-color, --inactive-color, --here-color …) gets its TextVar:
// the text the alert gives it (its TextVar's, or black where the theme has
// none) where that reaches MinContrast on the fill's alert color, else
// black or white, whichever contrasts more. --unavailable-color is left as LCARdS draws it: an
// unavailable control can't be used.
func ReadableText(vars, changed map[string]string, fills []string) {
	alerted := func(name string) (string, bool) {
		if v, ok := changed[name]; ok {
			return v, true
		}
		v, ok := vars[name]
		return v, ok
	}
	want := map[string]bool{}
	for _, f := range fills {
		want[f] = true
	}
	for name := range vars {
		if _, ok := vars[TextVar(name)]; ok {
			want[name] = true
		}
	}
	delete(want, "--unavailable-color")
	out := map[string]string{}
	for fill := range want {
		if strings.HasSuffix(fill, "-text") {
			continue
		}
		textVar := TextVar(fill)
		f, ok := alerted(fill)
		lf, isColor := Luminance(f)
		if !ok || !isColor {
			continue
		}
		text, ok := alerted(textVar)
		if !ok {
			text = "black"
		}
		if lt, ok := Luminance(text); ok && Contrast(lf, lt) >= MinContrast {
			out[textVar] = text
			continue
		}
		if Contrast(lf, 0) >= Contrast(lf, 1) {
			out[textVar] = "black"
		} else {
			out[textVar] = "white"
		}
	}
	for k, v := range out {
		changed[k] = v
	}
}

// Contrast is the contrast ratio of two relative luminances.
func Contrast(a, b float64) float64 {
	if a < b {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}

// Luminance is a #rgb, #rrggbb, black or white color's relative luminance.
func Luminance(c string) (float64, bool) {
	c = strings.TrimSpace(c)
	switch c {
	case "black":
		return 0, true
	case "white":
		return 1, true
	}
	if len(c) == 4 && c[0] == '#' {
		c = string([]byte{'#', c[1], c[1], c[2], c[2], c[3], c[3]})
	}
	var r, g, b int
	if n, _ := fmt.Sscanf(c, "#%02x%02x%02x", &r, &g, &b); n != 3 || len(c) != 7 {
		return 0, false
	}
	lin := func(v int) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b), true
}
