package site

import (
	"math"
	"strings"
	"testing"
)

// The width of the columns' row, as Chromium lays out a page of cells with
// 0 to 3 section panels (tools/oldcheck checks every page it draws the same
// way). Below about 150px the content's least width narrows the sidebar and
// holds the row wider than the stylesheets' sizes add up to: ColumnsWidth
// is then the least it can be.
var measured = []struct {
	screen Screen
	panels int
	row    float64
}{
	{Screen{480, 320}, 0, 406.75},
	{Screen{800, 480}, 0, 655.00},
	{Screen{1024, 600}, 0, 879.00},
	{Screen{1280, 720}, 0, 1105.00},
	{Screen{1280, 800}, 0, 1105.00},
	{Screen{1366, 768}, 0, 1191.00},
	{Screen{1600, 900}, 0, 1395.00},
	{Screen{1920, 1080}, 0, 1655.00},
	{Screen{2560, 1440}, 0, 2295.00},
	{Screen{480, 320}, 1, 246.75},
	{Screen{800, 480}, 1, 430.00},
	{Screen{1024, 600}, 1, 614.00},
	{Screen{1280, 720}, 1, 840.00},
	{Screen{1280, 800}, 1, 840.00},
	{Screen{1366, 768}, 1, 886.00},
	{Screen{1600, 900}, 1, 1040.00},
	{Screen{1920, 1080}, 1, 1300.00},
	{Screen{2560, 1440}, 1, 1940.00},
	{Screen{480, 320}, 2, 101.89},
	{Screen{800, 480}, 2, 200.00},
	{Screen{1024, 600}, 2, 344.00},
	{Screen{1280, 720}, 2, 570.00},
	{Screen{1280, 800}, 2, 570.00},
	{Screen{1366, 768}, 2, 576.00},
	{Screen{1600, 900}, 2, 680.00},
	{Screen{1920, 1080}, 2, 940.00},
	{Screen{2560, 1440}, 2, 1580.00},
	{Screen{480, 320}, 3, 101.89},
	{Screen{800, 480}, 3, 101.89},
	{Screen{1024, 600}, 3, 101.89},
	{Screen{1280, 720}, 3, 300.00},
	{Screen{1280, 800}, 3, 300.00},
	{Screen{1366, 768}, 3, 266.00},
	{Screen{1600, 900}, 3, 320.00},
	{Screen{1920, 1080}, 3, 580.00},
	{Screen{2560, 1440}, 3, 1220.00},
}

func TestColumnsWidth(t *testing.T) {
	for _, m := range measured {
		panels := make([]Panel, m.panels)
		got := ColumnsWidth(m.screen, panels)
		if m.row < 150 {
			if got > m.row {
				t.Errorf("%v, %d panels: %.2f, want at most the measured %.2f", m.screen, m.panels, got, m.row)
			}
			continue
		}
		if math.Abs(got-m.row) > 3 {
			t.Errorf("%v, %d panels: %.2f, measured %.2f", m.screen, m.panels, got, m.row)
		}
	}
}

// A column is a list of sections or { width, sections }; check warns about
// a page whose columns wrap on its screen.
func TestColumnWidths(t *testing.T) {
	src := `
pages:
  - path: a
    title: A
    screen: 1366x768
    columns:
      - { width: 600, sections: [{ type: cells, items: [{ entity: sensor.a }] }] }
      - { width: 12rem, sections: [{ type: cells, items: [{ entity: sensor.b }] }] }
      - [{ type: cells, items: [{ entity: sensor.c }] }]
`
	s := mustParse(t, src)
	if got := s.Pages[0].ColWidths; len(got) != 3 || got[0] != "600px" || got[1] != "12rem" || got[2] != "" {
		t.Fatalf("widths: %q", got)
	}
	// 600 + 204 + 400 and their gaps don't fit 1177px.
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0].Msg, "don't fit side by side on its 1366x768 screen") {
		t.Errorf("warnings: %+v", s.Warnings)
	}
	fits := strings.Replace(src, "- [{ type: cells, items: [{ entity: sensor.c }] }]", "- { width: 200, sections: [{ type: cells, items: [{ entity: sensor.c }] }] }", 1)
	if s := mustParse(t, fits); len(s.Warnings) != 0 {
		t.Errorf("600 + 204 + 200 warned: %+v", s.Warnings)
	}
	for _, c := range []struct{ src, want string }{
		{"pages:\n  - path: a\n    title: A\n    columns:\n      - { width: wide, sections: [{ type: cells, items: [{ entity: sensor.a }] }] }\n", "width: write a number of pixels"},
		{"pages:\n  - path: a\n    title: A\n    columns:\n      - { width: 200 }\n", "a column needs sections"},
		{"pages:\n  - path: a\n    title: A\n    columns:\n      - { grow: 2, sections: [{ type: cells, items: [{ entity: sensor.a }] }] }\n", `unknown setting "grow" in a column`},
	} {
		if _, err := Parse("t.yaml", []byte(c.src)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v, want %q", err, c.want)
		}
	}
}

// The frame's sidebar's height between the elbow and the closing block,
// as current Chromium lays out a one-page site (no banner or quick
// controls) at each screen.
var measuredSidebar = []struct {
	screen Screen
	h      float64
}{
	{Screen{3840, 2160}, 1659}, {Screen{1920, 1200}, 699}, {Screen{1920, 1080}, 579},
	{Screen{1680, 1050}, 724.5}, {Screen{1500, 1080}, 611.2}, {Screen{1456, 1100}, 631.2},
	{Screen{1454, 1100}, 631.27}, {Screen{1366, 768}, 513.2}, {Screen{1301, 1200}, 748.09},
	{Screen{1300, 1200}, 779.33}, {Screen{1300, 1079}, 755.41}, {Screen{1280, 1024}, 700.41},
	{Screen{1280, 800}, 545.2}, {Screen{1280, 720}, 465.2}, {Screen{1080, 1920}, 1523.53},
	{Screen{1080, 1080}, 683.53}, {Screen{1024, 768}, 513.2}, {Screen{1024, 600}, 405},
	{Screen{960, 1000}, 676.41}, {Screen{900, 1080}, 703.33}, {Screen{840, 1000}, 676.41},
	{Screen{800, 480}, 285}, {Screen{768, 1024}, 700.41}, {Screen{750, 700}, 445.2},
	{Screen{640, 480}, 285}, {Screen{600, 1024}, 730.41}, {Screen{526, 700}, 445.2},
	// 525px wide or less, the banner makes the upper elbow a little
	// taller: the reckoning may be a few px over.
	{Screen{525, 700}, 485.81}, {Screen{480, 800}, 585.81}, {Screen{390, 844}, 589.88},
	{Screen{480, 320}, 146.5}, {Screen{320, 240}, 66.5},
}

func TestSidebarHeight(t *testing.T) {
	for _, m := range measuredSidebar {
		got, over := SidebarHeight(m.screen), 1.0
		if m.screen.W <= 525 {
			over = 5
		}
		if got-m.h > over || m.h-got > 1 {
			t.Errorf("%v: %.2f, measured %.2f", m.screen, got, m.h)
		}
	}
	for _, c := range []struct {
		screen Screen
		fit    int
	}{{Screen{1920, 1080}, 13}, {Screen{1366, 768}, 11}, {Screen{1024, 600}, 9}, {Screen{800, 480}, 6}} {
		if got := SidebarFits(c.screen); got != c.fit {
			t.Errorf("%v holds %d, want %d", c.screen, got, c.fit)
		}
	}
}
