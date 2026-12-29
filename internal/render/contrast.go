package render

import (
	"fmt"
	"math"
	"strings"
)

// MinContrast is the contrast a usable control's text needs on its fill
// (lcars-spec C8): 4.5:1.
const MinContrast = 4.5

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
// whose variables are vars, the text colors that keep the text on fills
// readable. Each fill (fills, and every variable whose TextVar the theme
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
