package site

import (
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

// panelWidth is a panel's width and the gap right of it.
func panelWidth(sc Screen, sidebar bool) float64 {
	gap := 10.0
	if sc.W <= 525 {
		gap = 0.25 * rootFont(sc)
	}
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

// ColumnGap is the space right of each column (.col's margin, 2vw).
func ColumnGap(sc Screen) float64 { return 0.02 * float64(sc.W) }

// ColumnsWidth is the width of a page's row of columns: the screen less the
// body's and the frame's padding, the sidebar, the panels and main's left
// padding, plus the gap after the last column, which the row reaches into
// (.flexbox's negative margin). Columns are laid out in it, each its width
// and a gap, and wrap when they don't fit. On a small screen, content whose
// least width is more than that narrows the sidebar to make room, and the
// row is wider: this is the least it can be.
func ColumnsWidth(sc Screen, panels []Panel) float64 {
	w := float64(sc.W) - 5 // body's left padding
	if sc.W <= 525 {
		w -= 0.25 * rootFont(sc)
	} else {
		w -= 20
	}
	w -= barWidth(sc)
	for _, p := range panels {
		w -= panelWidth(sc, p.Buttons != nil)
	}
	switch {
	case sc.W <= 666:
		w -= 20
	case sc.W >= 1667:
		w -= 50
	default:
		w -= 0.03 * float64(sc.W)
	}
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
