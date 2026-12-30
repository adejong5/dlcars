package site

import (
	"math"
	"strconv"
	"strings"
)

// A dashboard page's columns share the width the frame leaves them, which
// the stylesheets size for the page's screen (lcars.compat.css,
// components.compat.css). These functions repeat those sizes, so check can
// tell a page whose columns wrap; tools/oldcheck compares ColumnsWidth with
// the browser's layout on every page it draws, so they stay in step.

// DefaultColumnWidth is a column's width when the site file gives none:
// .col's flex basis.
const DefaultColumnWidth = 400.0

// rootFont is a dashboard's rem in px: html.sized's font size.
func rootFont(sc Screen) float64 {
	switch {
	case sc.H <= 600:
		return 15
	case sc.H <= 800:
		return 17
	case sc.H <= 1079:
		return 19
	case sc.W <= 1300:
		return 19.2
	}
	return 22
}

// barWidth is --bar-width: the frame's sidebar, and a panel of buttons.
func barWidth(sc Screen) float64 {
	switch {
	case sc.W <= 525:
		return 62
	case sc.H <= 600, sc.W <= 750:
		return 120
	case sc.H <= 800, sc.W <= 950:
		return 150
	case sc.H <= 1079, sc.W <= 1300:
		return 180
	case sc.W <= 1500:
		return 200
	}
	return 240
}

// LayoutGap is a dashboard's one gap between its parts (--gap-layout):
// panels, the frame's sidebar, columns across and down, and the sections
// stacked in them.
const LayoutGap = 10.0

// innerCurve is --inner-curve, an elbow's inside corner: the smaller of
// the look's value for the screen's width and the step's for its height
// (components.compat.css, "Short screens").
func innerCurve(sc Screen) float64 {
	w := 60.0
	switch {
	case sc.W <= 750:
		w = 34
	case sc.W <= 1300:
		w = 40
	}
	h := w
	switch {
	case sc.H <= 600:
		h = 28
	case sc.H <= 800:
		h = 34
	case sc.H <= 1079:
		h = 40
	}
	return math.Min(w, h)
}

// panelWidth is a panel's width and the gap right of it.
func panelWidth(sc Screen, sidebar bool) float64 {
	gap := LayoutGap
	if sidebar {
		return barWidth(sc) + gap
	}
	for _, s := range []struct {
		upTo int
		w    float64
	}{{525, 150}, {750, 180}, {950, 220}, {1300, 260}, {1500, 300}} {
		if sc.W <= s.upTo {
			return s.w + gap
		}
	}
	return 350 + gap
}

// ColumnGap is the space right of each column (.col's margin).
func ColumnGap(sc Screen) float64 { return LayoutGap }

// ColumnsWidth is the width of a page's row of columns: the screen less the
// body's and the frame's padding (none on its left beside a panel), the
// sidebar, the panels and main's left padding (the inner curve), plus the
// gap after the last column, which the row reaches into (.flexbox's
// negative margin). Columns are laid out in it, each its width and a gap,
// and wrap when they don't fit. On a small screen, content whose least
// width is more than that narrows the sidebar to make room, and the row is
// wider: this is the least it can be.
func ColumnsWidth(sc Screen, panels []Panel) float64 {
	w := float64(sc.W) - 5 // body's left padding
	switch {
	case sc.W <= 525:
		w -= 0.25 * rootFont(sc) // the frame's right padding; none on its left
	case len(panels) > 0:
		w -= 15 // the frame's right padding: the last panel's gap is on its left
	default:
		w -= 20
	}
	w -= barWidth(sc)
	for _, p := range panels {
		w -= panelWidth(sc, p.Buttons != nil)
	}
	w -= innerCurve(sc) // main's left padding: where the inside corner ends
	return w + ColumnGap(sc)
}

// px is a column width (a CSS length, as lengthYAML writes it) in pixels on
// screen sc.
func (sc Screen) px(css string) (float64, bool) {
	for _, u := range []struct {
		unit string
		size float64
	}{{"px", 1}, {"rem", rootFont(sc)}, {"em", rootFont(sc)}, {"vh", float64(sc.H) / 100}} {
		if v, ok := strings.CutSuffix(css, u.unit); ok {
			f, err := strconv.ParseFloat(v, 64)
			return f * u.size, err == nil
		}
	}
	return 0, false
}

// ColumnsWrap reports whether a page's columns don't fit side by side on its
// screen, and how wide the row is.
func ColumnsWrap(p Page) (bool, float64) {
	row, need := ColumnsWidth(p.Screen, p.Panels), 0.0
	for i := range p.Cols {
		w := DefaultColumnWidth
		if i < len(p.ColWidths) && p.ColWidths[i] != "" {
			if f, ok := p.Screen.px(p.ColWidths[i]); ok {
				w = f
			}
		}
		need += w + ColumnGap(p.Screen)
	}
	return len(p.Cols) > 1 && need > row, row
}

// SidebarHeight is the height of the frame's sidebar between the lower
// elbow and the closing block (.dash-frame .blocks): the page blocks', or
// the buttons' of a sidebar the site file writes. It is the screen less
// the upper elbow (the home block and the site block), the divider, the
// sidebar's top, the closing block and the window's bottom 10px. A page
// whose banner and quick controls need more room than the upper elbow's
// blocks (on a screen 525px wide or less, or with its quick controls
// wrapped onto a second row) has a taller elbow, and a shorter sidebar.
func SidebarHeight(sc Screen) float64 {
	rem, w := rootFont(sc), float64(sc.W)
	divider := 0.5 * rem
	switch {
	case sc.H <= 600:
		divider = 4
	case sc.W <= 525:
		divider = 0.3 * rem
	case sc.W <= 1500:
		divider = 0.4 * rem
	}
	// By width: the site block's height and the sidebar's top, in steps.
	narrow := func(steps ...[3]float64) (site, top float64) {
		site, top = steps[0][1], steps[0][2]
		for _, s := range steps[1:] {
			if w <= s[0] {
				site, top = s[1], s[2]
			}
		}
		return site, top
	}
	var home, site, top, closing float64
	switch {
	case sc.H <= 600:
		home, closing = 44, 37
		site, top = narrow([3]float64{0, 60, 40}, [3]float64{525, 40, 38})
	case sc.H <= 800:
		home, closing = 64, 44
		site, top = narrow([3]float64{0, 80, 50}, [3]float64{525, 44, 44})
	case sc.H <= 1079:
		home, closing = 100, 46
		site, top = narrow([3]float64{0, 100, 60}, [3]float64{750, 80, 50}, [3]float64{525, 44, 44})
	default:
		// The home block is 11vw, from 90px to 160px.
		home, closing = 0.11*w, 60
		if sc.W >= 1455 {
			home = 160
		} else if sc.W <= 818 {
			home = 90
		}
		site, top = narrow([3]float64{0, 160, 100}, [3]float64{1500, 130, 100}, [3]float64{1300, 100, 100},
			[3]float64{750, 80, 100}, [3]float64{525, 44, 44})
	}
	return float64(sc.H) - home - site - divider - top - closing - 10
}

// SidebarFits is how many buttons, or page blocks, the frame's sidebar
// holds on screen sc, each at least MinButton tall.
func SidebarFits(sc Screen) int { return int(SidebarHeight(sc) / MinButton) }
