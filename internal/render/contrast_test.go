package render

import "testing"

// Every theme's controls that can be pressed, on and off, and the current
// page's sidebar block, have text at 4.5:1 or more on their fill (lcars-spec
// C8).
func TestControlTextContrast(t *testing.T) {
	for _, theme := range Themes() {
		v := ThemeVars(theme)
		for _, p := range [][2]string{
			{"--active-color", "--active-text"},
			{"--inactive-color", "--inactive-text"},
			{"--side-off-color", "--side-off-text"},
			{"--here-color", "--here-text"},
		} {
			fill, text := v[p[0]], v[p[1]]
			lf, ok1 := Luminance(fill)
			lt, ok2 := Luminance(text)
			if !ok1 || !ok2 {
				t.Errorf("%s: %s %q or %s %q isn't a color", theme, p[0], fill, p[1], text)
				continue
			}
			if c := Contrast(lf, lt); c < MinContrast {
				t.Errorf("%s: %s %s on %s %s is %.2f:1", theme, p[1], text, p[0], fill, c)
			}
		}
	}
}
