package site

import "strings"

// WeatherShown is a weather section as a page shows it: its layout,
// whether its clouds move, and how wide its planet's picture is there, in
// CSS pixels, as the page's screen and its column lay it out.
type WeatherShown struct {
	Layout  string
	Animate bool
	Width   float64
}

// WeatherShown are the site's weather sections with live clouds as their
// pages show them, for how much detail their planets' clouds need (a
// panel's on each page).
func (s *Site) WeatherShown() []WeatherShown {
	var out []WeatherShown
	for _, p := range s.Pages {
		rem := rootFont(p.Screen)
		widths := p.sectionWidths()
		for i, col := range p.Sections() {
			for _, sec := range col {
				w := sec.Weather
				if w == nil || w.Clouds != "live" {
					continue
				}
				avail := widths[i]
				width := avail // profile: the planet's edge across the section
				switch w.Layout {
				case "compact":
					width = min(7*rem, avail) // .wx-c-scan
				case "frame":
					width = min(24*rem, avail) // .wxf-body
				case "profile":
				default:
					width = min(13*rem, avail) // .wx-scan
				}
				out = append(out, WeatherShown{Layout: w.Layout, Animate: w.Animate, Width: width})
			}
		}
	}
	return out
}

// sectionWidths are how wide each of the page's columns of sections is, in
// Sections' order (its panels', then its columns'): a panel its width, and
// a column its least width and its share of what is left of its row
// (.col grows), the columns wrapping onto rows as they fit.
func (p Page) sectionWidths() []float64 {
	var out []float64
	for _, pn := range p.Panels {
		out = append(out, panelWidth(p.Screen, pn.Buttons != nil)-LayoutGap)
	}
	row, gap := ColumnsWidth(p.Screen, p.Panels), ColumnGap(p.Screen)
	least := make([]float64, len(p.Cols))
	for i := range p.Cols {
		least[i] = DefaultColumnWidth
		if i < len(p.ColWidths) && p.ColWidths[i] != "" {
			if f, ok := p.Screen.px(p.ColWidths[i]); ok {
				least[i] = f
			}
		}
	}
	for start := 0; start < len(least); {
		end, used := start+1, least[start]+gap // a row has one column at least
		for end < len(least) && used+least[end]+gap <= row {
			used += least[end] + gap
			end++
		}
		share := max(0, row-used) / float64(end-start)
		for i := start; i < end; i++ {
			out = append(out, min(least[i]+share, row-gap))
		}
		start = end
	}
	return out
}

// profileGauges is the room a profile's gauges take beside its picture, in
// rem (.wx-gauges), and profileLeast the picture's least width (.wx-limb):
// in a column narrower than both, the gauges go below the picture.
const (
	profileGauges = 14
	profileLeast  = 14
)

// shapeProfiles sets the Aspect of every profile weather section with a
// height: its height over its picture's width on the page that shows it
// narrowest, so the server draws no more of the planet than the picture
// shows. It stays unknown where the page can't tell: a height in em or
// vh, or a page whose screen or column widths are templates.
func (s *Site) shapeProfiles() {
	unknown := map[*Weather]bool{}
	for _, p := range s.Pages {
		rem := rootFont(p.Screen)
		widths := p.sectionWidths()
		for i, col := range p.Sections() {
			for _, sec := range col {
				w := sec.Weather
				if w == nil || w.Height == "" || unknown[w] {
					continue
				}
				h, ok := p.Screen.px(w.Height)
				known := strings.HasSuffix(w.Height, "px") || strings.HasSuffix(w.Height, "rem")
				if !ok || !known || len(p.Layout) > 0 {
					unknown[w], w.Aspect = true, 0
					continue
				}
				pic := widths[i] - profileGauges*rem
				if pic < profileLeast*rem {
					pic = widths[i]
				}
				w.Aspect = max(w.Aspect, h/pic)
			}
		}
	}
}
