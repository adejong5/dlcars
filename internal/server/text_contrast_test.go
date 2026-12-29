package server

import (
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

// In every theme, normally and in each alert, the text on the frame's and
// the sidebars' fills reaches 4.5:1 (lcars-spec C8, and C9 in an alert):
// on and off controls (quick controls, controls sections, side toggles and
// entity buttons) and the confirmation's buttons; the current page's
// block; the sidebar's page blocks (03 on the elbow), home block, site
// block and closing block; a sidebar's links, labels and entity buttons in
// the blocks' colors; a control, link or label a site file colors with a
// palette name; and the status pills. Unavailable controls can't be used,
// and keep LCARdS's colors.
func TestTextContrast(t *testing.T) {
	srv := exampleServer(t)
	modes := []string{alertGreen, "red_alert", "yellow_alert", "blue_alert", "gray_alert", "black_alert"}
	worst := map[bool]float64{false: 21, true: 21}
	worstAt := map[bool]string{}
	failed := map[string]int{}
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
			alert := mode != alertGreen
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
					failed[mode]++
					t.Errorf("%s %s %s: %s on %s is %.2f:1", theme, mode, what, txt, fill, c)
				}
				if c < worst[alert] {
					worst[alert], worstAt[alert] = c, theme+" "+mode+" "+what
				}
			}
			// Controls on and off, and the current page (also the
			// confirmation's cancel).
			check("on", v["--active-color"], v["--active-text"])
			check("off", v["--inactive-color"], v["--inactive-text"])
			check("current page", v["--here-color"], v["--here-text"])

			// The frame's sidebar: the page blocks (03 on the elbow), the
			// home block, the site block and the closing block.
			if haLCARS {
				check("page block", v["--lcars-ui-secondary"], v["--lcars-ui-secondary-text"])
				check("home", v["--home-fill"], v["--lcars-ui-secondary-text"])
				check("site block", v["--elbow-upper"], v["--lcars-ui-primary-text"])
				check("block 10", v["--block-10-fill"], v["--lcars-ui-quaternary-text"])
			} else {
				check("block 03", v["--elbow-lower"], text("var(--elbow-lower-text, var(--nav-text, #000))"))
				for _, n := range []string{"4", "5", "6", "7", "8"} {
					check("block "+n, v["--block-"+n+"-fill"], text("var(--block-"+n+"-text, var(--nav-text, #000))"))
				}
				check("home", v["--home-fill"], text("var(--home-text, #000)"))
				check("site block", v["--elbow-upper"], text("var(--elbow-upper-text, #000)"))
				check("block 10", v["--block-10-fill"], text("var(--block-10-text, var(--nav-text, #000))"))
			}
			// A site file's sidebar links and labels in the blocks'
			// colors, and its entity buttons while off.
			for i := 0; i < 5; i++ {
				fill := blockFill(i)
				check("link "+fill, text(fill), text(fillText(fill, "black")))
				check("entity off "+fill, text(fill), text(fillText(fill, "var(--theme-inactive-text)")))
			}
			// A control or link a site file colors with a palette name.
			for _, p := range site.Palette {
				fill := "var(--" + p + ")"
				check("on "+p, text(fill), text(fillText(fill, "var(--theme-active-text)")))
				check("off "+p, text(fill), text(fillText(fill, "var(--theme-inactive-text)")))
				check("link "+p, text(fill), text(fillText(fill, "black")))
			}
			// The status pills (text that isn't a control's should reach
			// 4.5:1 too).
			for _, n := range []string{"1", "2", "3", "4", "5", "6"} {
				check("pill "+n, v["--pill-"+n+"-color"], text("var(--pill-"+n+"-text, black)"))
			}
		}
	}
	for _, mode := range modes {
		if failed[mode] > 0 {
			t.Logf("%s: %d below 4.5:1", mode, failed[mode])
		}
	}
	t.Logf("lowest normally: %.2f:1 (%s)", worst[false], worstAt[false])
	t.Logf("lowest in an alert: %.2f:1 (%s)", worst[true], worstAt[true])
}
