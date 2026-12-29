package render

import (
	"fmt"
	"math"
	"testing"
)

// Every theme's controls that can be pressed, on and off, and the current
// page's sidebar block, have text at 4.5:1 or more on their fill (lcars-spec
// C8).
func TestControlTextContrast(t *testing.T) {
	for _, theme := range Themes() {
		v := ThemeVars(theme)
		for _, p := range [][2]string{
			{"--active-color", "--active-text"},
			{"--inactive-color", "--inactive-text"},
			{"--here-color", "--here-text"},
		} {
			fill, text := v[p[0]], v[p[1]]
			lf, ok1 := luminance(fill)
			lt, ok2 := luminance(text)
			if !ok1 || !ok2 {
				t.Errorf("%s: %s %q or %s %q isn't a color", theme, p[0], fill, p[1], text)
				continue
			}
			if c := contrast(lf, lt); c < 4.5 {
				t.Errorf("%s: %s %s on %s %s is %.2f:1", theme, p[1], text, p[0], fill, c)
			}
		}
	}
}

func contrast(a, b float64) float64 {
	if a < b {
		a, b = b, a
	}
	return (a + 0.05) / (b + 0.05)
}

// luminance is a #rgb, #rrggbb, black or white color's relative luminance.
func luminance(c string) (float64, bool) {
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
