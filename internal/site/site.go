// Package site is the dashboard definition: the pages, sections, elements and
// controls a site shows. A site is data, read from a YAML file (see LoadFile
// and docs/site-file/); the server renders whatever site it is given and can
// swap in a new one while running.
package site

import (
	"fmt"
	"time"
)

import (
	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/view"
	"maps"
)

// Site is one installation's dashboards.
type Site struct {
	Label string // installation name in the frame's 01 panel
	// Fields are its name written as a template (site), a live slot on
	// every page; Label is then the name until it has a result. Named:
	// the site file gives a name, which default banners begin with.
	Fields  Fields
	Named   bool
	Alert   Alert         // whether its pages follow LCARdS's alert mode
	Overlay *AlertOverlay // how they show an alert; nil: LCARdS's defaults
	Theme   Theme         // its pages' theme; zero: the server's default
	// Variables are what its templates read as variables.name.
	Variables Variables
	// Structure is the site file with structural templates (structure.go):
	// the site is built from it (Structure.Build) once they have results;
	// until then it has no pages.
	Structure *Structure
	seen      map[string]bool // the templates its build looked at (builder.seen)
	src       *buildSource    // the YAML it was built from (ChangedPages)
	Pages     []Page
	Controls  []Control // in file order
	// Sidebar is the frame's sidebar as the site file writes it, top to
	// bottom; nil: a block for each page.
	Sidebar []Button
	// Images are the image files its pictures show, by Name.
	Images map[string]*Image
	// Warnings are what loading the file set aside or found doubtful: Home
	// Assistant's layout settings, and images an old console may not show.
	Warnings []Problem
}

// Page is one dashboard: columns of sections under a banner, with its
// functional buttons (Controls, by control id) in the top-right array.
// Panels are the site's panels, the same on every page, left of the sidebar.
type Page struct {
	Slug, Title, Banner string
	// Fields are its title and banner written as templates (title,
	// banner), live slots; Title and Banner are then what shows until
	// they have results. AutoBanner: the site file gives no banner, so it
	// is the site's name and the title, following their templates.
	Fields     Fields
	AutoBanner bool
	// Layout are its screen and its columns' widths written as templates
	// (screen, columns.0.width), whose new results reload it; Screen and
	// ColWidths are then the defaults until they have results.
	Layout Fields
	Screen Screen
	// Theme is the page's theme: its own, else its site's; zero: the
	// server's default.
	Theme Theme
	// Variables are what its templates read as variables.name: its
	// site's, with its own over them.
	Variables Variables
	Controls  []Placed
	Panels    []Panel
	Cols      [][]Section
	// ColWidths are the columns' widths, CSS lengths, one per column: the
	// least a column takes on its row before it wraps below; "" is the
	// stylesheet's, DefaultColumnWidth.
	ColWidths []string
}

// MinButton is the least height of a sidebar button, a panel's or the
// frame's, and of a page block, in px (a touch target): they share their
// sidebar's height down to this.
const MinButton = 44

// Panel is a column left of a page's sidebar: either sections, like a page
// column, or a second sidebar of buttons.
type Panel struct {
	Sections []Section
	Buttons  []Button
}

// Button is one block of a sidebar, a panel's or the frame's: a control
// (Control, a control id), a link to a page (Page, its slug), an entity's
// state (Entity), or a block that only shows its Label. A link or a label
// has a Label and Color ("" = the page's title, the sidebar blocks' colors
// in turn); a control shows its own label and state.
type Button struct {
	Line  int
	Label string
	// Short is the short form drawn in place of the name (short_name);
	// "" the name.
	Short   string
	Control string
	// Look is a control button's, or an entity button's.
	Look  ButtonLook
	Page  string
	Color string
	// TextColor is a link's or label's text color; "" the theme's.
	TextColor string
	// Entity is the entity whose state the button shows; pressing it does
	// nothing. States are words for its states, and StateID names its
	// live slot.
	Entity  string
	States  map[string]string
	StateID string
	// EntityTpl is its entity written as a template: Entity is then the
	// template's mirror (Template.ID), which shows the entity it names.
	EntityTpl *Template
	// Fields are a button's settings written as templates: an entity
	// button's name, short name and its states' words (states.on), a page
	// link's or a label's name and short name (live slots), a page link's navigation_path (a
	// layout template, whose new result reloads every page; Page is then
	// "" until it has one, and Nav is set).
	Fields Fields
	Nav    bool
}

// Buttons is every sidebar's buttons: each sidebar panel's (every page has
// the same panels), then the frame's, if the site file writes it.
func (s *Site) Buttons() [][]Button {
	var bs [][]Button
	if len(s.Pages) > 0 {
		bs = panelButtons(s.Pages[0].Panels)
	}
	if s.Sidebar != nil {
		bs = append(bs, s.Sidebar)
	}
	return bs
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
	KindPicture  = "picture"  // an image file
	KindWeather  = "weather"  // a weather entity over a planet
)

// Section is one group on a page. Readout sections list Elems; a controls
// section lists Groups of control ids, one group per bezel piece (the last in
// the bottom piece, earlier ones in middle pieces).
type Section struct {
	Heading  string
	Kind     string
	PillCols int    // pill grid: 1 = wide rows, 3 = dense, 0 = default
	Color    string // bezel / readout color ("" = theme default)
	Elems    []Elem
	Groups   [][]Placed
	Chart    *chart.Spec // chart sections: the chart, its series one per elem
	// Fields are a chart's own settings' templates (its sources' are their
	// elems'): style.thresholds.0.value, yaxis.0.min.
	Fields Fields
	// Head are its heading and color written as templates (heading,
	// color), live slots; Heading and Color are then empty.
	Head Fields
	// Layout are its chart's, slider's or picture's sizes and its
	// picture's link written as templates (height, width,
	// navigation_path), whose new results reload the pages showing it;
	// the settings are then their defaults until they have results.
	Layout Fields
	// Refresh is how often a chart over time is drawn again, and the
	// shortest gap between a pie's, donut's, gauge's or slider's redraws
	// as its entities change; 0: the default. Timing is it written as a
	// template (refresh), read at each drawing: Refresh is then 0.
	Refresh time.Duration
	Timing  Fields
	Slider  *Slider  // slider sections
	Picture *Picture // picture sections
	Weather *Weather // weather sections
}

// Weather is a weather section: a weather entity's conditions drawn over a
// planet as a sensor scan shows them, with readouts of its temperature and
// humidity, today's high and low from its forecast, and an alert's
// severity.
type Weather struct {
	Line   int
	Entity string // a weather entity
	// Show are the parts it shows, of WeatherParts, in their order there.
	Show []string
	// Condition is how the condition shows, one of WeatherConditions:
	// drawn on the planet (icon), in words, or both.
	Condition string
	// Layout is how it is laid out, one of WeatherLayouts: the planet
	// with its readouts beside it (scan), small for a narrow column
	// (compact), the planet's edge from low orbit with gauges (profile),
	// or the planet between brackets with meters on them (frame).
	Layout string
	// Height is a profile layout's picture's height, a CSS length; "":
	// the shape of the planet's edge alone, 3/8 of its width.
	Height string
	// Aspect is, with a Height, how tall the picture is for its width at
	// most, as its pages lay it out (shapeProfiles); 0: unknown.
	Aspect float64
	// Animate moves the clouds over the planet, and a storm's lightning.
	Animate bool
	// Clouds are the planet's clouds, one of WeatherClouds: the whole
	// Earth's as satellites saw them (live, internal/clouds), or made up to
	// look like the weather at the place (conditions).
	Clouds string
	Alert  *WeatherAlert // nil: no alert
	// Lat and Lon are the place at the planet's middle, in degrees, when
	// Where is set; else Home Assistant's home.
	Lat, Lon float64
	Where    bool
}

// WeatherEntities are the weather entities the site's weather sections
// show, each once.
func (s *Site) WeatherEntities() []string {
	var ws []string
	for _, p := range s.Pages {
		for _, col := range p.Sections() {
			for _, sec := range col {
				if w := sec.Weather; w != nil && w.Entity != "" && !contains(ws, w.Entity) {
					ws = append(ws, w.Entity)
				}
			}
		}
	}
	return ws
}

// Shows reports whether the section shows a part.
func (w *Weather) Shows(part string) bool { return contains(w.Show, part) }

// WeatherAlert is the entity a weather section's alert follows: an alert
// while its state isn't off, none, 0, unknown or unavailable, of the
// severity its state gives, or its severity attribute.
type WeatherAlert struct {
	Entity    string
	Severity  string // the attribute that gives its severity; "": its state
	TitleAttr string // the attribute that names it; "": none
}

// WeatherParts are the parts a weather section can show,
// WeatherConditions the ways its condition shows, WeatherLayouts its
// layouts, and WeatherClouds the clouds its planet draws.
var (
	WeatherParts      = []string{"temperature", "humidity", "high_low", "condition", "alert"}
	WeatherConditions = []string{"both", "icon", "word"}
	WeatherLayouts    = []string{"scan", "compact", "profile", "frame"}
	WeatherClouds     = []string{"live", "conditions"}
)

// Picture is a picture section: an image file from the images folder beside
// the site file or from Home Assistant's www folder, or an entity's
// picture, bare or in a frame.
type Picture struct {
	Line   int    // where the section is in the site file
	Image  *Image // from the images folder; nil for Local's
	Local  string // a file in Home Assistant's www folder, /local/...: the server fetches it
	Entity string // an image, camera or person entity whose picture it shows, instead of a file
	Page   string // the page a press goes to (tap_action navigate); "": none
	Alt    string
	Frame  string // one of PictureFrames
	Height string // CSS length; "": the image's own shape at the box's width
	Width  string // CSS length; "": its column's
	Fit    string // how the image fills a box of Height: one of PictureFits
	Inline bool   // the SVG is drawn in the page (Image.Inline), where it takes the page's CSS
}

// PictureFrames are a picture's frames: none, the image frame (its heading
// is the frame's title) and the bracket. PictureFits are how an image fills
// a box of a set height, as CSS's background-size.
// PillRounded are the ends a cell or control pill can have rounded: both,
// none, or the left or right end only.
var PillRounded = []string{"both", "none", "left", "right"}

var (
	PictureFrames = []string{"none", "picture", "bracket"}
	PictureFits   = []string{"contain", "cover", "fill"}
	// PictureDomains are the entities whose picture a picture shows.
	PictureDomains = []string{"image", "camera", "person"}
)

// Image is an image file a site shows, read when the site loads.
type Image struct {
	// Name is its address under the site's _/image/: its content's hash,
	// then its extension, so a browser may keep it for good.
	Name string
	Type string // its content type
	Data []byte
	// Inline is an SVG rebuilt to be drawn in the page, for a picture
	// that asks; nil until one does.
	Inline     *InlineSVG
	inlineLeft []string // what rebuilding it left out
	inlineErr  error
}

// Slider is a slider section: LCARdS's slider card, drawn on the server
// (internal/slider), with a control the page sends the value from.
type Slider struct {
	Entity string
	// EntityTpl is its entity written as a template: Entity is then the
	// template's mirror, and the slider is drawn with, and sets, the entity
	// the mirror names.
	EntityTpl *Template
	Line      int            // where the section is in the site file
	Height    string         // CSS length; "" = the stylesheet's
	Width     string         // CSS length; "" = the column's
	Config    map[string]any // the lcards-slider card config, less its type
	// States are the other entities its text and style name, in
	// {states.domain.object_id.…} tokens or states['domain.object_id'] in a
	// template, sorted: it is drawn with what it reads of them (Reads), and
	// redrawn when that changes.
	States []string
	Reads  map[string]SliderRead // by entity, for each of States
	// Fields are its settings' templates the server runs: its control's
	// (control.min, control.locked) and the Jinja2 in its style and text
	// (style.track.color), whose results go in its config for each drawing
	// (Resolved). LCARdS runs its JavaScript and tokens itself.
	Fields Fields
}

// SliderRead is what a slider's settings read of another entity: its
// state, some of its attributes, or all of it (a template's
// states['…'], which may read any of it).
type SliderRead struct {
	All        bool
	State      bool
	Attributes []string // sorted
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
	Entity string
	// EntityTpl is its entity written as a template: Entity is then the
	// template's mirror (Template.ID), which shows the entity it names.
	EntityTpl *Template
	Rounded   string // cells: which ends are rounded, one of PillRounded; "" leaves it to the layout
	Line      int    // where the item is in the site file
	Kind      ElemKind
	Tile      view.TileSpec
	Bar       view.BarSpec
	Meter     view.MeterSpec
	Readout   view.ReadoutSpec
	Series    chart.Series
	keys      map[string]int // the item's own settings, by line
	// Fields are its settings written as templates; merged its settings
	// with its presets', and section its section's type, to build it
	// again with their results (Resolve).
	Fields  Fields
	merged  itemYAML
	section string
}

// Control is a stateful button bound to an entity: lit while its entity is
// active, and pressing it does its tap_action.
type Control struct {
	Line  int    // where the control is in the site file
	ID    string // action id (URL) and element identity
	Label string
	// Short is the short form drawn in place of the name (short_name);
	// "" the name.
	Short  string
	Entity string
	// EntityTpl is its entity written as a template: Entity is then the
	// template's mirror (Template.ID), which shows the entity it names, and
	// a press acts on the entity its button was drawn with (For).
	EntityTpl *Template
	Press     Press
	// Domain is the service's domain; Service a perform-action's service.
	Domain, Service string
	Data, Target    map[string]any // a perform-action's
	// ActiveWhen decides whether a state counts as on; nil = LCARdS's
	// active states.
	ActiveWhen func(state string) bool
	// Look is how its buttons show it, unless a place sets its own.
	Look ButtonLook
	// Fields are its settings written as templates: name, short_name,
	// and active (state_classification's), which gives true or false.
	Fields Fields
	// Call are its perform-action's settings written as templates, worked
	// out when it is pressed (Resolved): perform_action, data.<path> and
	// target.<key>.<n>.
	Call Fields
	// Confirm is its tap_action's confirmation: a press asks first. nil:
	// a press acts at once.
	Confirm *Confirm
}

// Confirm is a tap_action's confirmation, as Home Assistant's: a press
// asks before it acts, except on a console that stands for an exempt user.
type Confirm struct {
	Text   string   // the question; "" names the action ("Unlock Front Door?")
	Exempt []string // the Home Assistant user ids not asked
}

// Exempts reports whether a console that stands for Home Assistant user
// user ("" for none) is not asked.
func (c *Confirm) Exempts(user string) bool {
	return user != "" && contains(c.Exempt, user)
}

// ButtonLook is what a control button shows, as Home Assistant's button card:
// its name (ShowName), and its state (ShowState), which is StateContent
// as Home Assistant's tile card: "state", the button's ON or OFF, or
// attributes' values, joined with " · ".
type ButtonLook struct {
	ShowName, ShowState bool
	StateContent        []string // nil: "state"
	// Color and Text are its background and text colors in each state;
	// "" is the theme's (--active-color, --active-text and so on).
	Color, Text StateColors
	// Fields are its colors written as templates: color.active,
	// text_color.unavailable and so on.
	Fields Fields
}

// StateColors are a button's colors lit, not lit, and while its entity is
// unavailable or unknown: CSS colors, "" the theme's.
type StateColors struct {
	Active, Inactive, Unavailable string
}

// DefaultButtonLook is a control's look when it sets none: its name, as Home
// Assistant's button card shows.
var DefaultButtonLook = ButtonLook{ShowName: true}

// Placed is a control in a place on a page (a page's controls, a
// controls section), and how it looks there.
type Placed struct {
	ID      string
	Look    ButtonLook
	Rounded string // in a controls section: which ends are rounded, one of PillRounded; "" leaves it to the layout
}

// Press is what pressing a control does.
type Press int

const (
	PressToggle Press = iota // toggle the entity, as Home Assistant does
	PressAction              // a perform-action: always the same service
	PressNone                // nothing: the control only shows its state
)

// Call is a service call a press makes, and whether the control shows on
// once it is made, until the entity's change arrives.
type Call struct {
	Domain, Service string
	Data, Target    map[string]any
	On              bool
}

// Pressed is the call pressing the control makes with its entity in state;
// false for a control that does nothing.
func (c Control) Pressed(state string) (Call, bool) {
	target := map[string]any{"entity_id": c.Entity}
	switch c.Press {
	case PressNone:
		return Call{}, false
	case PressAction:
		return Call{Domain: c.Domain, Service: c.Service, Data: c.Data, Target: c.Target, On: c.Active(state)}, true
	}
	d, svc := toggleService(c.Domain, toggleOff[state])
	return Call{Domain: d, Service: svc, Target: target, On: !c.Active(state)}, true
}

// Active applies the control's state predicate (defaulted to LCARdS's
// active states).
func (c Control) Active(state string) bool {
	if c.ActiveWhen != nil {
		return c.ActiveWhen(state)
	}
	return Classification{}.IsActive(state)
}

// Palette is the theme's color vocabulary: each name is a --<name> variable
// and a font-/background-/button-/bullet- utility class family in
// lcars.compat.css. Other themes may restyle them; the names are the API.
// A site file may write a palette name wherever it takes a color.
var Palette = render.Palette

// LevelStops are the default meter/readout colors, low to high (theme roles).
var LevelStops = []string{"var(--level-low)", "var(--level-mid)", "var(--level-high)"}

// Alert is whether a site's pages follow LCARdS's alert mode
// (input_select.lcards_alert_mode): recolor and show the alert, or ignore it.
type Alert string

const (
	AlertFollow Alert = "follow" // the default
	AlertIgnore Alert = "ignore"
)

// Follows reports whether the site's pages follow LCARdS's alert mode.
func (s *Site) Follows() bool { return s.Alert != AlertIgnore }

// AlertOverlay is how a following site's pages show an alert, as LCARdS's
// alert overlay card does: the alert symbol over the page (display
// overlay) or in a band across it (display band), dismissed by a tap or a
// timer. Conditions holds a condition's own settings, by mode.
type AlertOverlay struct {
	Off        bool // alert_overlay: false
	Look       OverlayLook
	Conditions map[string]OverlayLook
}

// OverlayLook is the alert overlay's settings for every condition, or for
// one; in a condition, the zero value of a setting keeps the overlay's.
type OverlayLook struct {
	DismissMode  string // dismiss, reset, auto-dismiss, auto-reset
	AutoSeconds  int    // auto_dismiss_seconds; 0: none
	Display      string // overlay, band
	BandPosition string // top, center, bottom or NN%
	BandHeight   int    // px; 0: the default
	NoEmblem     bool   // band.emblem: false
	AlertText    string // alert_button.text.alert_text.content
	SubText      string // alert_button.text.sub_text.content
	// AlertTextTpl and SubTextTpl are the texts when they are templates,
	// such as LCARdS's alert message helper's,
	// {{ states('input_text.lcards_alert_message') }}.
	AlertTextTpl, SubTextTpl Template
	// Fields are its settings' templates (Resolve): dismiss_mode,
	// auto_dismiss_seconds, display, band.position, band.height and
	// band.emblem.
	Fields Fields
}

// For is the overlay's settings for mode: its condition's over its own,
// over LCARdS's defaults.
func (o *AlertOverlay) For(mode string) OverlayLook {
	l := OverlayLook{DismissMode: "dismiss", Display: "overlay", BandPosition: "center"}
	if o == nil {
		return l
	}
	for _, x := range []OverlayLook{o.Look, o.Conditions[mode]} {
		if x.DismissMode != "" {
			l.DismissMode = x.DismissMode
		}
		if x.AutoSeconds != 0 {
			l.AutoSeconds = x.AutoSeconds
		}
		if x.Display != "" {
			l.Display = x.Display
		}
		if x.BandPosition != "" {
			l.BandPosition = x.BandPosition
		}
		if x.BandHeight != 0 {
			l.BandHeight = x.BandHeight
		}
		l.NoEmblem = l.NoEmblem || x.NoEmblem
		if x.AlertText != "" || !x.AlertTextTpl.IsZero() {
			l.AlertText, l.AlertTextTpl = x.AlertText, x.AlertTextTpl
		}
		if x.SubText != "" || !x.SubTextTpl.IsZero() {
			l.SubText, l.SubTextTpl = x.SubText, x.SubTextTpl
		}
		// A setting the condition writes out replaces the overlay's
		// template for it, and its template the overlay's setting.
		for k, set := range map[string]bool{"dismiss_mode": x.DismissMode != "", "auto_dismiss_seconds": x.AutoSeconds != 0,
			"display": x.Display != "", "band.position": x.BandPosition != "", "band.height": x.BandHeight != 0, "band.emblem": x.NoEmblem} {
			if set {
				delete(l.Fields, k)
			}
		}
		if len(x.Fields) > 0 {
			l.Fields = maps.Clone(l.Fields)
			if l.Fields == nil {
				l.Fields = Fields{}
			}
			maps.Copy(l.Fields, x.Fields)
		}
	}
	return l
}
