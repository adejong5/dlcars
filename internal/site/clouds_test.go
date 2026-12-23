package site

import (
	"fmt"
	"testing"
)

func TestWeatherShown(t *testing.T) {
	wx := func(layout string) []Section { return []Section{{Weather: &Weather{Layout: layout, Clouds: "live"}}} }
	sc := Screen{1920, 1080} // a rem of 22px
	row := ColumnsWidth(sc, nil)
	p := Page{Screen: sc, Cols: [][]Section{wx("scan"), wx("profile"), wx("frame"), wx("compact"), {}}}
	got := (&Site{Pages: []Page{p}}).WeatherShown()
	// four columns of 400px fit a row, and share what's left of it; the
	// fifth wraps onto a row of its own
	col := 400 + (row-4*(400+LayoutGap))/4
	want := []WeatherShown{{"scan", false, 13 * 22}, {"profile", false, col}, {"frame", false, min(24*22, col)}, {"compact", false, 7 * 22}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("shown %v, want %v", got, want)
	}

	// a column on a row of its own fills it; a panel's is the panel's width
	p = Page{Screen: sc, Panels: []Panel{{Sections: []Section{{Weather: &Weather{Layout: "profile", Animate: true, Clouds: "live"}}, {Weather: &Weather{Layout: "scan", Clouds: "conditions"}}}}}, Cols: [][]Section{{}, wx("profile")}, ColWidths: []string{"1000px", "1000px"}}
	got = (&Site{Pages: []Page{p}}).WeatherShown()
	row = ColumnsWidth(sc, p.Panels)
	if want := []WeatherShown{{"profile", true, 350}, {"profile", false, row - LayoutGap}}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("shown %v, want %v", got, want)
	}
}
