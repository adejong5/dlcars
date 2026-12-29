package server

import (
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

// In every theme, normally and in each alert, the text of a control that
// can be used reaches 4.5:1 on its fill (lcars-spec C8, and C9 in an
// alert): on and off controls and the confirmation's buttons, and the
// current page's block; in an alert also the sidebar's page blocks, home
// block and links, and a control or link a site file colors with a
// palette name. Unavailable controls can't be used, and keep LCARdS's
// colors.
func TestAlertTextContrast(t *testing.T) {
	srv := exampleServer(t)
	modes := []string{alertGreen, "red_alert", "yellow_alert", "blue_alert", "gray_alert", "black_alert"}
	worst, worstAt := 21.0, ""
	for _, theme := range render.Themes() {
		haLCARS := render.HALCARSTheme(theme)
		for _, mode := range modes {
			v := srv.alertVarsFor(theme, mode)
			// text is the color a var(--x, fallback) reference reads, or a
			// color as it is.
			var text func(ref string) string
			text = func(ref string) string {
				name, fallback, ok := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(ref, "var("), ")"), ", ")
				if !strings.HasPrefix(ref, "var(") {
					return ref
				}
				if val, set := v[name]; set {
					return val
				}
				if !ok {
					return ""
				}
				return text(fallback)
			}
			check := func(what, fill, txt string) {
				t.Helper()
				lf, ok1 := render.Luminance(fill)
				lt, ok2 := render.Luminance(txt)
				if !ok1 || !ok2 {
					t.Errorf("%s %s %s: fill %q or text %q isn't a color", theme, mode, what, fill, txt)
					return
				}
				c := render.Contrast(lf, lt)
				if c < render.MinContrast {
					t.Errorf("%s %s %s: %s on %s is %.2f:1", theme, mode, what, txt, fill, c)
				}
				if c < worst {
					worst, worstAt = c, theme+" "+mode+" "+what
				}
			}
			// Controls on and off, and the current page (also the
			// confirmation's cancel).
			check("on", v["--active-color"], v["--active-text"])
			check("off", v["--inactive-color"], v["--inactive-text"])
			check("current page", v["--here-color"], v["--here-text"])

			if mode == alertGreen {
				// The sidebar's and a site file's colors are the theme's
				// and the site file's (dlcars check warns of the latter).
				continue
			}
			// The frame's sidebar: the page blocks (03 on the elbow), and
			// the home block.
			if haLCARS {
				check("page block", v["--lcars-ui-secondary"], v["--lcars-ui-secondary-text"])
				check("home", v["--home-fill"], v["--lcars-ui-secondary-text"])
			} else {
				check("block 03", v["--elbow-lower"], text("var(--elbow-lower-text, var(--nav-text, #000))"))
				for _, n := range []string{"4", "5", "6", "7", "8"} {
					check("block "+n, v["--block-"+n+"-fill"], text("var(--block-"+n+"-text, var(--nav-text, #000))"))
				}
				check("home", v["--home-fill"], text("var(--home-text, #000)"))
			}
			// A site file's sidebar links in the blocks' colors.
			for i := 0; i < 5; i++ {
				fill := blockFill(i)
				check("link "+fill, text(fill), text(fillText(fill, "black")))
			}
			// A control or link a site file colors with a palette name.
			for _, p := range site.Palette {
				fill := "var(--" + p + ")"
				check("on "+p, text(fill), text(fillText(fill, "var(--theme-active-text)")))
				check("off "+p, text(fill), text(fillText(fill, "var(--theme-inactive-text)")))
				check("link "+p, text(fill), text(fillText(fill, "black")))
			}
		}
	}
	t.Logf("lowest: %.2f:1 (%s)", worst, worstAt)
}
