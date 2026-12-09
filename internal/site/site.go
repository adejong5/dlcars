// Package site is the dashboard definition: the pages, sections, elements and
// controls a site shows. A site is data, read from a YAML file (see LoadFile
// and docs/site-file/); the server renders whatever site it is given and can
// swap in a new one while running.
package site

import "fmt"

import (
	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/view"
)

// Site is one installation's dashboards.
type Site struct {
	Label    string // installation name in the frame's 01 panel
	Pages    []Page
	Controls []Control // in file order
}

// Page is one dashboard: columns of sections under a banner, with its
// functional buttons (Controls, by control id) in the top-right array.
// Panels are the site's panels, the same on every page, left of the sidebar.
type Page struct {
	Slug, Title, Banner string
	Screen              Screen
	Controls            []string
	Panels              []Panel
	Cols                [][]Section
}

// Panel is a column left of a page's sidebar: either sections, like a page
// column, or a second sidebar of buttons.
type Panel struct {
	Sections []Section
	Buttons  []Button
}

// Button is one block of a sidebar panel: a control (Control, a control id),
// a link to a page (Page, its slug), or a block that only shows its Label.
// Label and Color are set ("" = the page's title, the theme's panel colours
// in turn) for a link or a label; a control shows its own label and state.
type Button struct {
	Line    int
	Label   string
	Control string
	Page    string
	Color   string
}

// Sections returns every column of sections the page shows, left to right:
// each panel's (none for a sidebar panel), then the page's own columns.
func (p Page) Sections() [][]Section {
	var cols [][]Section
	for _, pn := range p.Panels {
		cols = append(cols, pn.Sections)
	}
	return append(cols, p.Cols...)
}

// Screen is the size, in CSS pixels, a page is laid out for.
type Screen struct{ W, H int }

func (s Screen) String() string { return fmt.Sprintf("%dx%d", s.W, s.H) }

// DefaultScreen is a page's screen when the site file doesn't set one;
// MinScreen and MaxScreen bound the sizes it may set.
var (
	DefaultScreen = Screen{1920, 1080}
	MinScreen     = Screen{320, 240}
	MaxScreen     = Screen{7680, 4320}
)

// Section kinds, as written in the site file.
const (
	KindCells    = "cells"    // pill tiles
	KindBars     = "bars"     // horizontal bar rows
	KindMeters   = "meters"   // segmented vertical meters
	KindReadouts = "readouts" // readout stack
	KindCascade  = "cascade"  // data cascade (numbers only)
	KindControls = "controls" // a bezel of toggle pills
	KindChart    = "chart"    // a history chart
	KindSlider   = "slider"   // an LCARdS slider
)

// Section is one group on a page. Readout sections list Elems; a controls
// section lists Groups of control ids, one group per bezel piece (the last in
// the bottom piece, earlier ones in middle pieces).
type Section struct {
	Heading  string
	Kind     string
	PillCols int    // pill grid: 1 = wide rows, 3 = dense, 0 = default
	Color    string // bezel / readout colour ("" = theme default)
	Elems    []Elem
	Groups   [][]string
	Chart    *chart.Spec // chart sections: the chart, its series one per elem
	Slider   *Slider     // slider sections
}

// Slider is a slider section: LCARdS's slider card, drawn on the server
// (internal/slider), with a control the page sends the value from.
type Slider struct {
	Entity string
	Line   int            // where the section is in the site file
	Height string         // CSS length; "" = the stylesheet's
	Config map[string]any // the lcards-slider card config, less its type
}

// SliderPresets are LCARdS's slider presets, and SliderComponents the
// drawings a slider's component picks from (a preset sets one).
var (
	SliderPresets = []string{"pills-basic", "pills-left-border", "pills-left-border-rounded",
		"gauge-basic", "gauge-left-border", "gauge-left-border-rounded", "shaped-horizontal", "shaped-vertical",
		"ring", "picard-ring", "picard-gauge-vertical", "picard-gauge-column"}
	SliderComponents = []string{"default", "picard", "demo", "shaped", "ring"}
)

// ElemKind selects an element's presentation; the value is the name of the
// fragment template that renders it.
type ElemKind string

const (
	ElemTile    ElemKind = "cell"
	ElemBar     ElemKind = "bar-row"
	ElemMeter   ElemKind = "meter-block"
	ElemReadout ElemKind = "readout"
	ElemSeries  ElemKind = "series" // one series of a chart
)

// Elem is one live readout: an entity and how to present it. The spec
// matching Kind is set. (Cascade sections use Tile specs for cell text.)
type Elem struct {
	Entity  string
	Line    int // where the item is in the site file
	Kind    ElemKind
	Tile    view.TileSpec
	Bar     view.BarSpec
	Meter   view.MeterSpec
	Readout view.ReadoutSpec
	Series  chart.Series
	keys    map[string]int // the item's own settings, by line
}

// Control is a stateful button bound to an actionable entity.
type Control struct {
	Line   int    // where the control is in the site file
	ID     string // action id (URL) and element identity
	Label  string
	Domain string
	Entity string
	SvcOn  string // "" = turn_on
	SvcOff string // "" = turn_off
	// ActiveWhen decides whether a state counts as on; nil = IsActive.
	ActiveWhen func(state string) bool
}

// Services returns the control's on/off services, defaulted.
func (c Control) Services() (on, off string) {
	on, off = c.SvcOn, c.SvcOff
	if on == "" {
		on = "turn_on"
	}
	if off == "" {
		off = "turn_off"
	}
	return
}

// Active applies the control's state predicate (defaulted to IsActive).
func (c Control) Active(state string) bool {
	if c.ActiveWhen != nil {
		return c.ActiveWhen(state)
	}
	return IsActive(state)
}

// IsActive reports whether a toggleable entity is on. Switches and lights are
// literally "on"; climate reports its mode (heat_cool, off, …), so anything
// but off/unknown counts as running.
func IsActive(state string) bool {
	switch state {
	case "off", "unknown", "unavailable", "":
		return false
	}
	return true
}

// Palette is the theme's colour vocabulary: each name is a --<name> variable
// and a font-/background-/button-/bullet- utility class family in
// lcars.compat.css. Other themes may restyle them; the names are the API.
// A site file may write a palette name wherever it takes a colour.
var Palette = []string{
	"african-violet", "almond", "almond-creme", "blue", "bluey", "butterscotch",
	"gold", "golden-orange", "gray", "green", "ice", "lilac", "lima-bean",
	"magenta", "mars", "moonlit-violet", "orange", "peach", "red", "sky",
	"space-white", "sunflower", "tomato", "violet-creme",
}

// LevelStops are the default meter/readout colours, low to high (theme roles).
var LevelStops = []string{"var(--level-low)", "var(--level-mid)", "var(--level-high)"}
