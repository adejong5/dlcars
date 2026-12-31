package site

import (
	_ "embed"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/view"
)

// reserved slugs are server routes a page cannot shadow. The rest of the
// server's are under /_/, which no slug can name.
var reserved = map[string]bool{"healthz": true}

var (
	slugRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	idRe     = regexp.MustCompile(`^[a-z0-9_]+$`)
	entityRe = regexp.MustCompile(`^[a-z0-9_]+\.[a-z0-9_]+$`)
	cssVarRe = regexp.MustCompile(`^var\(--[a-zA-Z0-9-]+\)$`)
	screenRe = regexp.MustCompile(`^([0-9]{3,4})x([0-9]{3,4})$`)
	hexRe    = regexp.MustCompile(`^#(?:[0-9a-fA-F]{3}|[0-9a-fA-F]{4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
)

// Problem is one thing wrong with a site file, at a line (0 = whole file).
type Problem struct {
	Line int
	Msg  string
}

// Errors is every problem found in a site file. Its message lists them one per
// line as "file:line: message".
type Errors struct {
	File     string
	Problems []Problem
}

func (e *Errors) Error() string {
	var b strings.Builder
	for i, p := range e.Problems {
		if i > 0 {
			b.WriteByte('\n')
		}
		if p.Line > 0 {
			fmt.Fprintf(&b, "%s:%d: %s", e.File, p.Line, p.Msg)
		} else {
			fmt.Fprintf(&b, "%s: %s", e.File, p.Msg)
		}
	}
	return b.String()
}

// LoadFile reads and checks a site file. On any problem it returns an *Errors
// listing all of them (as far as the file could be read) and no site.
func LoadFile(path string) (*Site, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(path, data)
}

// Parse checks site YAML; name is the file's path, used in error messages,
// and its pictures' images are in the images folder beside it.
func Parse(name string, data []byte) (*Site, error) {
	st, _, err := parse(name, data)
	return st, err
}

// parse is Parse, with the image files the site names (whether it loaded
// or not) as they were when it read them, for the watcher.
func parse(name string, data []byte) (*Site, map[string]fileStamp, error) {
	img := newImageFiles(name)
	defer img.close()
	st, err := parseWith(name, data, img)
	return st, img.stamps, err
}

func parseWith(name string, data []byte, img *imageFiles) (*Site, error) {
	errs := &Errors{File: name}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		errs.Problems = append(errs.Problems, yamlProblems(err)...)
		return nil, errs
	}
	if len(root.Content) == 0 {
		return &Site{Label: defaultLabel}, nil // empty file: no pages
	}
	checkTags(&root, errs)
	if len(errs.Problems) > 0 {
		return nil, errs
	}
	warns, problems := migrate(&root)
	if len(problems) > 0 {
		errs.Problems = append(errs.Problems, problems...)
		sortProblems(errs.Problems)
		return nil, errs
	}
	// Structural templates: the site is built once they have results.
	x, built, err := structure(name, &root, warns, img)
	switch {
	case err != nil:
		return nil, err
	case x != nil:
		return &Site{Label: defaultLabel, Structure: x}, nil
	case built != nil:
		return built, nil
	}
	return finish(&root, warns, errs, img)
}

// finish builds the site from its file, read and migrated (warns are the
// migration's).
func finish(root *yaml.Node, warns []Problem, errs *Errors, img *imageFiles) (*Site, error) {
	var f fileYAML
	if err := root.Decode(&f); err != nil {
		errs.Problems = append(errs.Problems, yamlProblems(err)...)
		return nil, errs
	}
	s := build(&f, errs, img)
	if len(errs.Problems) > 0 {
		sortProblems(errs.Problems)
		return nil, errs
	}
	s.Warnings = append(warns, s.Warnings...)
	sortProblems(s.Warnings)
	s.src = sourceOf(root)
	return s, nil
}

func sortProblems(ps []Problem) {
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Line < ps[j].Line })
}

const defaultLabel = "LCARS"

// DefaultBanner is the banner of a page whose site file gives none: its
// title, after the site's name when the site file gives one, in their own
// case (the stylesheet draws the banner in capitals).
func DefaultBanner(site, title string) string {
	if site == "" {
		return title
	}
	return site + " • " + title
}

// ── file schema ─────────────────────────────────────────────

type fileYAML struct {
	Title     string               `yaml:"title"`
	Alert     string               `yaml:"alert"`
	Overlay   *overlayYAML         `yaml:"alert_overlay"`
	Theme     themeYAML            `yaml:"theme"`
	Variables variablesYAML        `yaml:"variables"`
	Presets   orderedMap[itemYAML] `yaml:"presets"`
	Controls  orderedMap[ctlYAML]  `yaml:"controls"`
	Panels    []panelYAML          `yaml:"panels"`
	Sidebar   []buttonYAML         `yaml:"sidebar"`
	Pages     []pageYAML           `yaml:"pages"`
	line      int
	keys      map[string]int // setting → its line
}

type pageYAML struct {
	Path         string        `yaml:"path"`
	Title        string        `yaml:"title"`
	Banner       string        `yaml:"banner"`
	Screen       string        `yaml:"screen"`
	Theme        themeYAML     `yaml:"theme"`
	Variables    variablesYAML `yaml:"variables"`
	QuickActions []placeYAML   `yaml:"quick_actions"`
	Columns      []columnYAML  `yaml:"columns"`
	line         int
	keys         map[string]int // setting → its line
}

type sectionYAML struct {
	Heading    string        `yaml:"heading"`
	Type       string        `yaml:"type"`
	Columns    int           `yaml:"columns"`
	Color      string        `yaml:"color"`
	Items      []itemYAML    `yaml:"items"`
	Groups     [][]placeYAML `yaml:"groups"`
	ChartType  string        `yaml:"chart_type"`
	GraphSpan  string        `yaml:"graph_span"`
	Refresh    string        `yaml:"refresh"`
	Height     *lengthYAML   `yaml:"height"`
	Width      *lengthYAML   `yaml:"width"`
	Image      string        `yaml:"image"`
	AltText    string        `yaml:"alt_text"`
	Frame      string        `yaml:"frame"`
	FitMode    string        `yaml:"fit_mode"`
	Inline     bool          `yaml:"inline"`
	ImageEnt   string        `yaml:"image_entity"`
	TapAction  *actionYAML   `yaml:"tap_action"`
	YAxis      []axisYAML    `yaml:"yaxis"`
	StateBands []bandYAML    `yaml:"state_bands"`
	Style      *styleYAML    `yaml:"style"`
	Sources    []sourceYAML  `yaml:"sources"`
	Slider     *sliderYAML   `yaml:"-"` // a slider section, decoded on its own
	Weather    *weatherYAML  `yaml:"-"` // a weather section, decoded on its own
	line       int
	keys       map[string]int
}

// sliderYAML is a slider section: LCARdS's slider card config, the part a
// slider drawn on the server can honor, with the section's heading and
// height.
type sliderYAML struct {
	Heading         string         `yaml:"heading"`
	Type            string         `yaml:"type"`
	Height          *lengthYAML    `yaml:"height"`
	Width           *lengthYAML    `yaml:"width"`
	Entity          string         `yaml:"entity"`
	Preset          string         `yaml:"preset"`
	Component       string         `yaml:"component"`
	Control         *controlYAML   `yaml:"control"`
	Style           map[string]any `yaml:"style"`
	Text            map[string]any `yaml:"text"`
	RangesAttribute string         `yaml:"ranges_attribute"`
	StateAttribute  string         `yaml:"state_attribute"`
	Refresh         string         `yaml:"refresh"`
	line            int
	keys            map[string]int
}

// controlYAML is a slider's control: its range, and how it sets the value.
type controlYAML struct {
	Min         *float64 `yaml:"min"`
	Max         *float64 `yaml:"max"`
	Step        *float64 `yaml:"step"`
	Attribute   string   `yaml:"attribute"`
	Locked      *bool    `yaml:"locked"`
	LiveUpdate  *bool    `yaml:"live_update"`
	InvertValue *bool    `yaml:"invert_value"`
	line        int
	keys        map[string]int
	tpls        map[string]rawTemplate
}

// sliderKeys are LCARdS slider card settings a slider drawn on the server
// can't honor, and the site file's own that a slider doesn't take.
var sliderKeys = map[string]string{
	"items":      "a slider names one entity, as LCARdS's slider card does: entity: light.bridge",
	"min_width":  "set the slider's width",
	"min_height": "set the slider's height",
}

func init() {
	for _, k := range []string{"animations", "value_tween", "show_animation", "animation_speed", "drag_badge", "sounds"} {
		sliderKeys[k] = "LCARdS animates a slider in the browser; Duotronic LCARS draws it on the server, once for each change"
	}
	for _, k := range []string{"rules", "data_sources", "variables", "triggers_update", "zones", "debug_zones", "id", "tags", "state_classification"} {
		sliderKeys[k] = "it needs LCARdS running in the browser; Duotronic LCARS draws a slider on the server"
	}
	for _, k := range []string{"tap_action", "hold_action", "double_tap_action"} {
		sliderKeys[k] = "a slider's actions need LCARdS in the browser; give the page a control instead"
	}
}

// weatherYAML is a weather section.
type weatherYAML struct {
	Heading   string            `yaml:"heading"`
	Type      string            `yaml:"type"`
	Entity    string            `yaml:"entity"`
	Show      []string          `yaml:"show"`
	Condition string            `yaml:"condition"`
	Layout    string            `yaml:"layout"`
	Animate   *bool             `yaml:"animate"`
	Clouds    string            `yaml:"clouds"`
	Alert     *weatherAlertYAML `yaml:"alert"`
	Latitude  *float64          `yaml:"latitude"`
	Longitude *float64          `yaml:"longitude"`
	Height    *lengthYAML       `yaml:"height"`
	line      int
	keys      map[string]int
}

// weatherAlertYAML is a weather section's alert.
type weatherAlertYAML struct {
	Entity            string `yaml:"entity"`
	SeverityAttribute string `yaml:"severity_attribute"`
	TitleAttribute    string `yaml:"title_attribute"`
	line              int
	keys              map[string]int
}

func (w *weatherYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain weatherYAML
	keys, err := strictDecode(n, (*plain)(w), "a weather section")
	if err != nil {
		return err
	}
	w.line, w.keys = n.Line, keys
	return nil
}

func (a *weatherAlertYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain weatherAlertYAML
	keys, err := strictDecode(n, (*plain)(a), "a weather section's alert")
	if err != nil {
		return err
	}
	a.line, a.keys = n.Line, keys
	return nil
}

func (sl *sliderYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain sliderYAML
	if err := hint(n, sliderKeys); err != nil {
		return err
	}
	keys, err := strictDecode(n, (*plain)(sl), "a slider section")
	if err != nil {
		return err
	}
	sl.line, sl.keys = n.Line, keys
	return nil
}

func (c *controlYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain controlYAML
	tpls := takeTemplates(n, "control.", "min", "max", "step", "locked")
	keys, err := strictDecode(n, (*plain)(c), "a slider's control")
	if err != nil {
		return err
	}
	c.line, c.keys, c.tpls = n.Line, keys, tpls
	return nil
}

// scalarAt is the value of a mapping's key, or "".
func scalarAt(n *yaml.Node, key string) string {
	if n.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key && n.Content[i+1].Kind == yaml.ScalarNode {
			return n.Content[i+1].Value
		}
	}
	return ""
}

// styleYAML is a chart's style: the part of LCARdS's that Duotronic LCARS takes.
type styleYAML struct {
	Thresholds []thresholdYAML `yaml:"thresholds"`
	ZeroLine   bool            `yaml:"zero_line"`
	Legend     *legendYAML     `yaml:"legend"`
	Gauge      *gaugeYAML      `yaml:"gauge"`
	Radar      *radarYAML      `yaml:"radar"`
	line       int
	keys       map[string]int
}

type legendYAML struct {
	Show *bool `yaml:"show"`
}

// gaugeYAML is LCARdS's style.gauge, for a gauge or a radial bar.
type gaugeYAML struct {
	StartAngle *float64 `yaml:"start_angle"`
	EndAngle   *float64 `yaml:"end_angle"`
	Min        *float64 `yaml:"min"`
	Max        *float64 `yaml:"max"`
	Hollow     *float64 `yaml:"hollow"`
	Total      *bool    `yaml:"total"`
	Percent    *bool    `yaml:"percent"`
	line       int
	keys       map[string]int
}

// radarYAML is LCARdS's style.radar.
type radarYAML struct {
	Min  *float64 `yaml:"min"`
	Max  *float64 `yaml:"max"`
	line int
	keys map[string]int
}

// sourceYAML is one of a chart's sources, in LCARdS's words. It is built as
// an item (item), so presets apply: a preset's label and decimals are a
// source's name and float_precision.
type sourceYAML struct {
	Entity         string       `yaml:"entity"`
	Preset         stringList   `yaml:"preset"`
	Name           *string      `yaml:"name"`
	Unit           *string      `yaml:"unit"`
	FloatPrecision *int         `yaml:"float_precision"`
	Color          *string      `yaml:"color"`
	States         sourceStates `yaml:"states"`
	Type           *string      `yaml:"type"`
	Curve          *string      `yaml:"curve"`
	StrokeWidth    *float64     `yaml:"stroke_width"`
	StrokeDash     *float64     `yaml:"stroke_dash"`
	Opacity        *float64     `yaml:"opacity"`
	Statistics     *statsYAML   `yaml:"statistics"`
	GroupBy        *groupYAML   `yaml:"group_by"`
	MinDuration    *string      `yaml:"min_duration"`
	YAxisID        *string      `yaml:"yaxis_id"`
	Path           stringList   `yaml:"path"`
	Feeds          *string      `yaml:"feeds"`
	PartOf         *string      `yaml:"part_of"`
	line           int
	keys           map[string]int
	tpls           map[string]rawTemplate
}

// sourceTemplates are the settings of a chart's source that may be
// templates.
var sourceTemplates = []string{"name", "unit", "float_precision", "color"}

// sourceStates are a rangeBar source's states: LCARdS's list of the states
// to draw, or a mapping of them to the words on their bars.
type sourceStates struct {
	draw  []string
	words map[string]string
}

func (st *sourceStates) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return n.Decode((*stringList)(&st.draw))
	}
	var m orderedMap[string]
	if err := n.Decode(&m); err != nil {
		return err
	}
	st.draw, st.words = m.Keys, m.Vals
	return nil
}

// item is the source as an item.
func (sy sourceYAML) item() itemYAML {
	return itemYAML{Entity: sy.Entity, Preset: sy.Preset, Name: sy.Name, Unit: sy.Unit, FloatPrecision: sy.FloatPrecision,
		Color: sy.Color, States: sy.States.words, Type: sy.Type, Curve: sy.Curve, StrokeWidth: sy.StrokeWidth, StrokeDash: sy.StrokeDash,
		Opacity: sy.Opacity, Statistics: sy.Statistics, GroupBy: sy.GroupBy, MinDuration: sy.MinDuration, YAxisID: sy.YAxisID,
		Path: sy.Path, Feeds: sy.Feeds, PartOf: sy.PartOf, line: sy.line, keys: sy.keys, tpls: sy.tpls}
}

// lengthYAML is a size: a number of pixels, as LCARdS reads one, or a CSS
// length written out.
type lengthYAML struct {
	css  string
	raw  string // as the file writes it, for a template
	ok   bool
	line int
}

var lengthRe = regexp.MustCompile(`^(\d+(?:\.\d+)?)(px|rem|em|vh)$`)

func (l *lengthYAML) UnmarshalYAML(n *yaml.Node) error {
	l.line = n.Line
	if n.Kind != yaml.ScalarNode {
		return nil
	}
	l.raw = n.Value
	l.css, l.ok = ParseLength(n.Value)
	return nil
}

type axisYAML struct {
	ID       string   `yaml:"id"`
	Show     *bool    `yaml:"show"`
	Opposite bool     `yaml:"opposite"`
	Min      *float64 `yaml:"min"`
	Max      *float64 `yaml:"max"`
	Decimals *int     `yaml:"decimals"`
	line     int
	keys     map[string]int
	tpls     map[string]rawTemplate
}

type bandYAML struct {
	Entity      string     `yaml:"entity"`
	Attribute   string     `yaml:"attribute"`
	States      stringList `yaml:"states"`
	MinDuration string     `yaml:"min_duration"`
	Color       bandColor  `yaml:"color"`
	Opacity     *float64   `yaml:"opacity"`
	Label       bool       `yaml:"label"`
	line        int
	keys        map[string]int
}

// bandColor is one color, or a color per state or class of states.
type bandColor struct {
	one  string
	per  orderedMap[string]
	line int
}

func (c *bandColor) UnmarshalYAML(n *yaml.Node) error {
	c.line = n.Line
	if n.Kind == yaml.ScalarNode {
		c.one = n.Value
		return nil
	}
	if n.Kind != yaml.MappingNode {
		return lineErr{n.Line, "a band's color is one color, or a mapping of states to colors"}
	}
	return n.Decode(&c.per)
}

type thresholdYAML struct {
	Value *float64 `yaml:"value"`
	Label string   `yaml:"label"`
	Color string   `yaml:"color"`
	Dash  bool     `yaml:"dash"`
	line  int
	tpls  map[string]rawTemplate
}

type statsYAML struct {
	Type   string `yaml:"type"`
	Period string `yaml:"period"`
	line   int
}

type groupYAML struct {
	Func     string `yaml:"func"`
	Duration string `yaml:"duration"`
	Fill     string `yaml:"fill"`
	line     int
}

// itemYAML is one element, or a preset (without entity/preset). Pointer
// fields distinguish "not set" from zero, so presets merge correctly. The
// fields without a YAML name are a chart source's own (sourceYAML).
type itemYAML struct {
	Entity         string            `yaml:"entity"`
	Preset         stringList        `yaml:"preset"`
	Name           *string           `yaml:"name"`
	ShortName      *string           `yaml:"short_name"`
	Unit           *string           `yaml:"unit"`
	FloatPrecision *int              `yaml:"float_precision"`
	Min            *float64          `yaml:"min"`
	Max            *float64          `yaml:"max"`
	SegmentCount   *int              `yaml:"segment_count"`
	Segments       []segmentYAML     `yaml:"segments"`
	Color          *string           `yaml:"color"`
	States         map[string]string `yaml:"states"`
	Animations     []animationYAML   `yaml:"animations"`
	Rounded        *string           `yaml:"rounded"`
	Type           *string           `yaml:"-"`
	Curve          *string           `yaml:"-"`
	StrokeWidth    *float64          `yaml:"-"`
	StrokeDash     *float64          `yaml:"-"`
	Opacity        *float64          `yaml:"-"`
	Statistics     *statsYAML        `yaml:"-"`
	GroupBy        *groupYAML        `yaml:"-"`
	MinDuration    *string           `yaml:"-"`
	YAxisID        *string           `yaml:"-"`
	Path           stringList        `yaml:"-"`
	Feeds          *string           `yaml:"-"`
	PartOf         *string           `yaml:"-"`
	line           int
	keys           map[string]int // settings written in this mapping → line
	// tpls are its settings written as templates (fields.go), by key.
	tpls map[string]rawTemplate
}

// itemTemplates are the item settings that may be templates; states'
// words, segments' from and color, and animations' while may be too.
var itemTemplates = []string{"name", "short_name", "unit", "float_precision", "min", "max", "segment_count", "color"}

type ctlYAML struct {
	Name                string          `yaml:"name"`
	ShortName           *string         `yaml:"short_name"`
	Entity              string          `yaml:"entity"`
	TapAction           *actionYAML     `yaml:"tap_action"`
	StateClassification *classYAML      `yaml:"state_classification"`
	ShowName            *bool           `yaml:"show_name"`
	ShowState           *bool           `yaml:"show_state"`
	StateContent        stringList      `yaml:"state_content"`
	Color               *stateColorYAML `yaml:"color"`
	TextColor           *stateColorYAML `yaml:"text_color"`
	line                int
	keys                map[string]int
	tpls                map[string]rawTemplate // its name's and short name's templates
	entityTpl           *Template              // its entity's, read by control
}

// stateColorYAML is a control's color or text color: one color, or
// LCARdS's state map, { active, inactive, unavailable }. One color is the
// color lit (color, as Home Assistant's tile card's) or every state's
// (text_color, as LCARdS reads a plain color).
type stateColorYAML struct {
	Active, Inactive, Unavailable *string
	one                           *string // written as one color
	line                          int
	keys                          map[string]int
	// tpls are its colors written as templates: active, inactive,
	// unavailable, or one.
	tpls map[string]rawTemplate
}

func (c *stateColorYAML) UnmarshalYAML(n *yaml.Node) error {
	c.line = n.Line
	if n.Kind == yaml.ScalarNode {
		if looksTemplate(n) {
			c.tpls = map[string]rawTemplate{"one": {n.Value, n.Line}}
			return nil
		}
		v := n.Value
		c.one = &v
		return nil
	}
	c.tpls = takeTemplates(n, "", "active", "inactive", "unavailable")
	type plain struct {
		Active      *string `yaml:"active"`
		Inactive    *string `yaml:"inactive"`
		Unavailable *string `yaml:"unavailable"`
	}
	var v plain
	keys, err := strictDecode(n, &v, "a control's colors (one color, or active, inactive and unavailable)")
	if err != nil {
		return err
	}
	c.Active, c.Inactive, c.Unavailable, c.keys = v.Active, v.Inactive, v.Unavailable, keys
	return nil
}

// stateColors sets what c says on base: one color is the color lit, or
// with all every state's. A color c writes, as a color or a template,
// replaces fs's template for it (key.active and so on); its templates
// are parsed with entity's.
func (b *builder) stateColors(base StateColors, fs Fields, c *stateColorYAML, key string, all bool, entity string) (StateColors, Fields) {
	if c == nil {
		return base, fs
	}
	fs = maps.Clone(fs)
	states := []string{"active"}
	if all {
		states = []string{"active", "inactive", "unavailable"}
	}
	if _, one := c.tpls["one"]; c.one != nil || one {
		v := ""
		if c.one != nil {
			v = b.color(c.line, *c.one)
		}
		var ft Fields
		if r, ok := c.tpls["one"]; ok {
			ft = b.fields(map[string]rawTemplate{"one": r}, entity, key+": ")
		}
		for _, s := range states {
			delete(fs, key+"."+s)
			if t, ok := ft["one"]; ok {
				if fs == nil {
					fs = Fields{}
				}
				fs[key+"."+s] = t
			}
		}
		if c.one == nil {
			return base, fs
		}
		if all {
			return StateColors{v, v, v}, fs
		}
		base.Active = v
		return base, fs
	}
	for _, s := range []struct {
		v   *string
		dst *string
		key string
	}{{c.Active, &base.Active, "active"}, {c.Inactive, &base.Inactive, "inactive"}, {c.Unavailable, &base.Unavailable, "unavailable"}} {
		if s.v != nil {
			*s.dst = b.color(at(c.keys, s.key, c.line), *s.v)
			delete(fs, key+"."+s.key)
		}
	}
	for k, t := range b.fields(c.tpls, entity, key+".") {
		if fs == nil {
			fs = Fields{}
		}
		fs[key+"."+k] = t
	}
	if c.Active == nil && c.Inactive == nil && c.Unavailable == nil && len(c.tpls) == 0 {
		b.add(c.line, "%s: one color, or active, inactive and unavailable", key)
	}
	return base, fs
}

// placeYAML is a control in a place, a page's controls or a controls
// section's group: its id, or { control, show_name, show_state,
// state_content } to show it there otherwise than its own settings say.
type placeYAML struct {
	Control      string          `yaml:"control"`
	ShowName     *bool           `yaml:"show_name"`
	ShowState    *bool           `yaml:"show_state"`
	StateContent stringList      `yaml:"state_content"`
	Color        *stateColorYAML `yaml:"color"`
	TextColor    *stateColorYAML `yaml:"text_color"`
	Rounded      *string         `yaml:"rounded"`
	line         int
	keys         map[string]int
}

func (p *placeYAML) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		p.Control, p.line = n.Value, n.Line
		return nil
	}
	type plain placeYAML
	keys, err := strictDecode(n, (*plain)(p), "a control's place")
	if err != nil {
		return err
	}
	p.line, p.keys = n.Line, keys
	return nil
}

// actionYAML is a tap_action, in Home Assistant's and LCARdS's words: the
// part a console can do.
type actionYAML struct {
	Action         string         `yaml:"action"`
	PerformAction  string         `yaml:"perform_action"`
	Data           map[string]any `yaml:"data"`
	Target         *targetYAML    `yaml:"target"`
	NavigationPath string         `yaml:"navigation_path"`
	Confirmation   *confirmYAML   `yaml:"confirmation"`
	line           int
	keys           map[string]int
}

// confirmYAML is a tap_action's confirmation, as Home Assistant takes it:
// true, false, or { text, exemptions: [{ user }] }.
type confirmYAML struct {
	Text       string       `yaml:"text"`
	Exemptions []exemptYAML `yaml:"exemptions"`
	on         bool         // true, or written as a mapping
	line       int
	keys       map[string]int
}

func (c *confirmYAML) UnmarshalYAML(n *yaml.Node) error {
	c.line = n.Line
	if n.Kind == yaml.ScalarNode {
		if err := n.Decode(&c.on); err != nil {
			return lineErr{n.Line, fmt.Sprintf("confirmation %q: true, false, or { text, exemptions }", n.Value)}
		}
		return nil
	}
	type plain confirmYAML
	keys, err := strictDecode(n, (*plain)(c), "confirmation")
	if err != nil {
		return err
	}
	c.keys, c.on = keys, true
	return nil
}

// exemptYAML is a confirmation's exemption: a Home Assistant user not
// asked.
type exemptYAML struct {
	User string `yaml:"user"`
	line int
}

func (e *exemptYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain exemptYAML
	if _, err := strictDecode(n, (*plain)(e), "a confirmation's exemption"); err != nil {
		return err
	}
	e.line = n.Line
	return nil
}

// actionKeys are tap_action settings a console can't honor, and Home
// Assistant's older names.
var actionKeys = map[string]string{
	"service":            "write perform_action, Home Assistant's name for it",
	"service_data":       "write data, Home Assistant's name for it",
	"entity":             "a control's action acts on the control's entity",
	"navigation_replace": "a console has no browser history to replace",
	"haptic":             "a console doesn't vibrate",
	"sound":              "a console plays no sounds",
}

func (a *actionYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain actionYAML
	if err := hint(n, actionKeys); err != nil {
		return err
	}
	keys, err := strictDecode(n, (*plain)(a), "tap_action")
	if err != nil {
		return err
	}
	a.line, a.keys = n.Line, keys
	return nil
}

// targetYAML is a perform-action's target, as Home Assistant takes it.
type targetYAML struct {
	EntityID stringList `yaml:"entity_id"`
	DeviceID stringList `yaml:"device_id"`
	AreaID   stringList `yaml:"area_id"`
	FloorID  stringList `yaml:"floor_id"`
	LabelID  stringList `yaml:"label_id"`
}

func (t *targetYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain targetYAML
	_, err := strictDecode(n, (*plain)(t), "target")
	return err
}

// classYAML is LCARdS's state_classification, the part that decides whether
// a button is lit.
type classYAML struct {
	Active   []string `yaml:"active"`
	Inactive []string `yaml:"inactive"`
	Else     string   `yaml:"else"`
	line     int
	keys     map[string]int
	tpls     map[string]rawTemplate // active, written as a template that gives true or false
}

func (c *classYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain classYAML
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			if k := n.Content[i].Value; k != "active" && k != "inactive" && k != "else" {
				return lineErr{n.Content[i].Line, fmt.Sprintf("state_classification %q: a group of your own is for LCARdS's state maps; a control is lit (active) or not, so it takes active, inactive and else", k)}
			}
		}
	}
	tpls := takeTemplates(n, "", "active")
	keys, err := strictDecode(n, (*plain)(c), "state_classification")
	if err != nil {
		return err
	}
	c.line, c.keys, c.tpls = n.Line, keys, tpls
	if len(tpls) > 0 && (c.Inactive != nil || c.Else != "") {
		return lineErr{n.Line, "state_classification: a template for active decides alone; leave out inactive and else"}
	}
	return nil
}

// segmentYAML is one color of a meter or readout, as a segment of Home
// Assistant's gauge card: the color from a value up.
type segmentYAML struct {
	From  *float64 `yaml:"from"`
	Color string   `yaml:"color"`
	line  int
}

func (sg *segmentYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain segmentYAML
	if err := hint(n, map[string]string{"label": "a meter and a readout show the value, not a segment's label"}); err != nil {
		return err
	}
	if _, err := strictDecode(n, (*plain)(sg), "a segment"); err != nil {
		return err
	}
	sg.line = n.Line
	return nil
}

// renamed are settings that have a new name, by where they are written.
var (
	renamedTop = map[string]string{
		"site": "the installation's name is its title, as a Home Assistant dashboard's: title: …",
	}
	renamedPage = map[string]string{
		"slug":     "a page's address is its path, as a Home Assistant view's: path: …",
		"controls": "the buttons under the banner are quick_actions: quick_actions: [ … ]",
	}
	renamedSection = map[string]string{
		"pill_cols": "the pill grid is columns: 1, 2 or 3",
		"fit":       "write fit_mode, as Home Assistant's picture cards do",
	}
)

func (f *fileYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain fileYAML
	if err := hint(n, renamedTop); err != nil {
		return err
	}
	keys, err := strictDecode(n, (*plain)(f), "the site file")
	if err != nil {
		return err
	}
	f.line, f.keys = n.Line, keys
	return nil
}

func (p *pageYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain pageYAML
	if err := hint(n, renamedPage); err != nil {
		return err
	}
	keys, err := strictDecode(n, (*plain)(p), "a page")
	if err != nil {
		return err
	}
	p.line, p.keys = n.Line, keys
	return nil
}

// chartKeys are where a chart's settings are in LCARdS's chart card, for
// settings written elsewhere.
var chartKeys = map[string]string{
	"min":               "a chart's range is LCARdS's: yaxis: [{ min, max }], or on a gauge or radialBar style: { gauge: { min, max } }",
	"max":               "a chart's range is LCARdS's: yaxis: [{ min, max }], or on a gauge or radialBar style: { gauge: { min, max } }",
	"thresholds":        "thresholds go under style, as in LCARdS: style: { thresholds: [...] }",
	"zero_line":         "zero_line goes under style, as in LCARdS: style: { zero_line: true }",
	"legend":            "the legend goes under style, as in LCARdS: style: { legend: { show: true } }",
	"gauge":             "gauge goes under style, as in LCARdS: style: { gauge: { ... } }",
	"gauge_start_angle": "write style: { gauge: { start_angle } }",
	"gauge_end_angle":   "write style: { gauge: { end_angle } }",
	"gauge_total":       "write style: { gauge: { total } }",
	"value_format":      "write style: { gauge: { percent: true } }",
}

// sourceKeys are item settings a chart source writes in LCARdS's words.
var sourceKeys = map[string]string{
	"label":    "a source's label is its name, as in LCARdS",
	"decimals": "a source's decimals are its float_precision, as in LCARdS",
}

// hint reports the first key in a mapping that hints name.
func hint(n *yaml.Node, hints map[string]string) error {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if h, ok := hints[n.Content[i].Value]; ok {
			return lineErr{n.Content[i].Line, fmt.Sprintf("unknown setting %q: %s", n.Content[i].Value, h)}
		}
	}
	return nil
}

func (s *sectionYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain sectionYAML
	if scalarAt(n, "type") == KindSlider {
		sl := &sliderYAML{}
		if err := n.Decode(sl); err != nil {
			return err
		}
		*s = sectionYAML{Heading: sl.Heading, Type: KindSlider, Slider: sl, line: sl.line, keys: sl.keys}
		return nil
	}
	if scalarAt(n, "type") == KindWeather {
		w := &weatherYAML{}
		if err := n.Decode(w); err != nil {
			return err
		}
		*s = sectionYAML{Heading: w.Heading, Type: KindWeather, Weather: w, line: w.line, keys: w.keys}
		return nil
	}
	if err := hint(n, renamedSection); err != nil {
		return err
	}
	if err := hint(n, chartKeys); err != nil {
		return err
	}
	keys, err := strictDecode(n, (*plain)(s), "a section")
	if err != nil {
		return err
	}
	s.line, s.keys = n.Line, keys
	return nil
}

// sourceOnly are the settings only a chart's sources take.
var sourceOnly = map[string]string{}

func init() {
	for _, k := range []string{"type", "curve", "stroke_width", "stroke_dash", "opacity", "statistics", "group_by", "min_duration", "yaxis_id", "path", "feeds", "part_of"} {
		sourceOnly[k] = "it is a chart source's: a chart lists sources, not items, as LCARdS's chart card does"
	}
}

func (it *itemYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain itemYAML
	if err := hint(n, sourceOnly); err != nil {
		return err
	}
	tpls := takeItemTemplates(n)
	keys, err := strictDecode(n, (*plain)(it), "an item")
	if err != nil {
		return err
	}
	it.line, it.keys, it.tpls = n.Line, keys, tpls
	return nil
}

// takeItemTemplates takes an item's templates out of its mapping
// (takeTemplates): its own settings', its states' words', its segments'
// and its animations' while.
func takeItemTemplates(n *yaml.Node) map[string]rawTemplate {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	tpls := takeTemplates(n, "", itemTemplates...)
	if st := valueAt(n, "states"); st != nil && st.Kind == yaml.MappingNode {
		var words []string
		for i := 0; i+1 < len(st.Content); i += 2 {
			words = append(words, st.Content[i].Value)
		}
		tpls = joinRaw(tpls, takeTemplates(st, "states.", words...))
	}
	if sg := valueAt(n, "segments"); sg != nil && sg.Kind == yaml.SequenceNode {
		for i, x := range sg.Content {
			tpls = joinRaw(tpls, takeTemplates(x, fmt.Sprintf("segments.%d.", i), "from", "color"))
		}
	}
	if an := valueAt(n, "animations"); an != nil && an.Kind == yaml.SequenceNode {
		for i, x := range an.Content {
			tpls = joinRaw(tpls, takeTemplates(x, fmt.Sprintf("animations.%d.", i), "while"))
		}
	}
	return tpls
}

// animationYAML is one of an item's animations, in LCARdS's words: a
// preset, played while a condition on the item's entity holds.
type animationYAML struct {
	Trigger         string     `yaml:"trigger"`
	Preset          string     `yaml:"preset"`
	Entity          string     `yaml:"entity"`
	While           *whileYAML `yaml:"while"`
	Loop            any        `yaml:"loop"`
	Duration        any        `yaml:"duration"`
	EssentialMotion bool       `yaml:"essential_motion"`
	Enabled         *bool      `yaml:"enabled"`
	ID              string     `yaml:"id"`
	line            int
	// whileIs is its while template's result (Elem.Resolve).
	whileIs *bool
}

// whileYAML is LCARdS's while: state and not_state compare the text and
// are used alone; the number bounds combine.
type whileYAML struct {
	State    *string  `yaml:"state"`
	NotState *string  `yaml:"not_state"`
	Above    *float64 `yaml:"above"`
	AtLeast  *float64 `yaml:"at_least"`
	Below    *float64 `yaml:"below"`
	AtMost   *float64 `yaml:"at_most"`
	line     int
}

// animationKeys are LCARdS's animation settings a page drawn on the
// server can't honor, and why.
var animationKeys = map[string]string{
	"params":        "blink, strobe and pulse play with LCARdS's default params; duration sets their speed",
	"delay":         "an animation starts when the value is drawn",
	"ease":          "each preset keeps LCARdS's default easing",
	"alternate":     "each preset plays back the other way on each loop, as LCARdS's default",
	"target":        "an item's animation moves its value",
	"targets":       "an item's animation moves its value",
	"effect":        "an item has no background animations",
	"attribute":     "an item's animation watches its entity's state",
	"from_state":    "a page redraws a value whenever it changes, so a play on one change can't be told from a redraw: use while",
	"to_state":      "a page redraws a value whenever it changes, so a play on one change can't be told from a redraw: use while",
	"check_on_load": "a while animation plays whenever its condition holds, page load included",
	"datasource":    "an item's animation watches its entity",
}

func (a *animationYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain animationYAML
	if err := hint(n, animationKeys); err != nil {
		return err
	}
	if _, err := strictDecode(n, (*plain)(a), "an animation"); err != nil {
		return err
	}
	a.line = n.Line
	return nil
}

func (w *whileYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain whileYAML
	if _, err := strictDecode(n, (*plain)(w), "while"); err != nil {
		return err
	}
	w.line = n.Line
	return nil
}

// AnimationPresets are LCARdS's animation presets the stylesheet draws.
var AnimationPresets = []string{"blink", "strobe", "pulse"}

func (t *thresholdYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain thresholdYAML
	tpls := takeTemplates(n, "", "value", "label", "color")
	if _, err := strictDecode(n, (*plain)(t), "a threshold"); err != nil {
		return err
	}
	t.line, t.tpls = n.Line, tpls
	return nil
}

func (a *axisYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain axisYAML
	tpls := takeTemplates(n, "", "min", "max")
	keys, err := strictDecode(n, (*plain)(a), "an axis")
	if err != nil {
		return err
	}
	a.line, a.keys, a.tpls = n.Line, keys, tpls
	return nil
}

func (st *styleYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain styleYAML
	keys, err := strictDecode(n, (*plain)(st), "a chart's style")
	if err != nil {
		return err
	}
	st.line, st.keys = n.Line, keys
	return nil
}

func (l *legendYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain legendYAML
	_, err := strictDecode(n, (*plain)(l), "legend")
	return err
}

func (r *radarYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain radarYAML
	keys, err := strictDecode(n, (*plain)(r), "radar")
	if err != nil {
		return err
	}
	r.line, r.keys = n.Line, keys
	return nil
}

func (sy *sourceYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain sourceYAML
	if err := hint(n, sourceKeys); err != nil {
		return err
	}
	tpls := takeTemplates(n, "", sourceTemplates...)
	keys, err := strictDecode(n, (*plain)(sy), "a source")
	if err != nil {
		return err
	}
	sy.line, sy.keys, sy.tpls = n.Line, keys, tpls
	return nil
}

func (g *gaugeYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain gaugeYAML
	keys, err := strictDecode(n, (*plain)(g), "gauge")
	if err != nil {
		return err
	}
	g.line, g.keys = n.Line, keys
	return nil
}

func (bd *bandYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain bandYAML
	keys, err := strictDecode(n, (*plain)(bd), "a state band")
	if err != nil {
		return err
	}
	bd.line, bd.keys = n.Line, keys
	return nil
}

func (st *statsYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain statsYAML
	if _, err := strictDecode(n, (*plain)(st), "statistics"); err != nil {
		return err
	}
	st.line = n.Line
	return nil
}

func (g *groupYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain groupYAML
	if _, err := strictDecode(n, (*plain)(g), "group_by"); err != nil {
		return err
	}
	g.line = n.Line
	return nil
}

// controlKeys are a card's action settings a control doesn't take.
var controlKeys = map[string]string{
	"hold_action":       "a control acts on a tap: use tap_action",
	"double_tap_action": "a control acts on a tap: use tap_action",
}

func (c *ctlYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain ctlYAML
	if err := hint(n, controlKeys); err != nil {
		return err
	}
	tpls := takeTemplates(n, "", "name", "short_name")
	keys, err := strictDecode(n, (*plain)(c), "a control")
	if err != nil {
		return err
	}
	c.line, c.keys, c.tpls = n.Line, keys, tpls
	return nil
}

// stringList accepts a single string or a list of strings.
type stringList []string

func (l *stringList) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		*l = stringList{n.Value}
		return nil
	}
	var v []string
	if err := n.Decode(&v); err != nil {
		return err
	}
	*l = v
	return nil
}

// orderedMap decodes a mapping keeping its keys in file order.
type orderedMap[T any] struct {
	Keys  []string
	Vals  map[string]T
	Lines map[string]int
}

func (m *orderedMap[T]) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return lineErr{n.Line, "expected a mapping of names to settings"}
	}
	m.Vals, m.Lines = map[string]T{}, map[string]int{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if _, dup := m.Vals[k.Value]; dup {
			return lineErr{k.Line, fmt.Sprintf("%q is defined twice (first at line %d)", k.Value, m.Lines[k.Value])}
		}
		var t T
		if err := v.Decode(&t); err != nil {
			return err
		}
		m.Keys = append(m.Keys, k.Value)
		m.Vals[k.Value] = t
		m.Lines[k.Value] = k.Line
	}
	return nil
}

// ── strict decoding ─────────────────────────────────────────

type lineErr struct {
	line int
	msg  string
}

func (e lineErr) Error() string { return fmt.Sprintf("line %d: %s", e.line, e.msg) }

// strictDecode rejects keys v's struct doesn't declare (with a suggestion),
// then decodes. It returns each key present with its line.
func strictDecode(n *yaml.Node, v any, what string) (map[string]int, error) {
	if n.Kind != yaml.MappingNode {
		return nil, lineErr{n.Line, fmt.Sprintf("%s must be a mapping of settings", what)}
	}
	allowed := yamlFields(v)
	set := map[string]int{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k := n.Content[i].Value
		if k == "<<" {
			continue // YAML merge key
		}
		if !allowed[k] {
			return nil, lineErr{n.Content[i].Line, fmt.Sprintf("unknown setting %q in %s%s", k, what, suggest(k, allowed))}
		}
		set[k] = n.Content[i].Line
	}
	return set, n.Decode(v)
}

// yamlFields lists the yaml keys a struct (pointer) declares.
func yamlFields(v any) map[string]bool {
	t := reflect.TypeOf(v).Elem()
	m := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		if tag := strings.Split(t.Field(i).Tag.Get("yaml"), ",")[0]; tag != "" && tag != "-" {
			m[tag] = true
		}
	}
	return m
}

// suggest returns ` (did you mean "x"?)` for the closest name, if close.
func suggest(got string, names map[string]bool) string {
	best, bestD := "", 3
	for n := range names {
		if d := editDistance(got, n); d < bestD || (d == bestD && n < best && best != "") {
			best, bestD = n, d
		}
	}
	if best == "" {
		return ""
	}
	return fmt.Sprintf(" (did you mean %q?)", best)
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}

// checkTags rejects application tags such as Home Assistant's !include: this
// loader reads one plain YAML file.
func checkTags(n *yaml.Node, errs *Errors) {
	if strings.HasPrefix(n.Tag, "!") && !strings.HasPrefix(n.Tag, "!!") {
		msg := fmt.Sprintf("YAML tag %s is not supported", n.Tag)
		if n.Tag == "!include" || strings.HasPrefix(n.Tag, "!include_") {
			msg += "; !include is not available yet, so keep the whole site in one file"
		}
		errs.Problems = append(errs.Problems, Problem{n.Line, msg})
	}
	for _, c := range n.Content {
		checkTags(c, errs)
	}
}

var yamlLineRe = regexp.MustCompile(`^(?:yaml: )?line (\d+): (.*)$`)

// yamlProblems turns a decode error into line-numbered problems.
func yamlProblems(err error) []Problem {
	var le lineErr
	if errors.As(err, &le) {
		return []Problem{{le.line, le.msg}}
	}
	var lines []string
	var te *yaml.TypeError
	if errors.As(err, &te) {
		lines = te.Errors
	} else {
		lines = []string{err.Error()}
	}
	var ps []Problem
	for _, l := range lines {
		if m := yamlLineRe.FindStringSubmatch(l); m != nil {
			n, _ := strconv.Atoi(m[1]) // digits, by yamlLineRe
			ps = append(ps, Problem{n, friendlyType(m[2])})
		} else {
			ps = append(ps, Problem{0, strings.TrimPrefix(l, "yaml: ")})
		}
	}
	return ps
}

// friendlyType rewrites Go type names in yaml errors into plain words.
func friendlyType(s string) string {
	r := strings.NewReplacer(
		"into float64", "into a number", "into *float64", "into a number",
		"into int", "into a whole number", "into *int", "into a whole number",
		"into string", "into text", "into *string", "into text",
		"into []string", "into a list of text", "into site.stringList", "into text or a list",
		"into [][]string", "into a list of lists", "into map[string]string", "into a mapping",
		"into []site.pageYAML", "into a list of pages", "into [][]site.sectionYAML", "into a list of columns",
		"into []site.sectionYAML", "into a list of sections", "into []site.itemYAML", "into a list of items",
		"into *bool", "into true or false", "into bool", "into true or false",
		"into []site.thresholdYAML", "into a list of thresholds", "into site.statsYAML", "into a mapping",
		"into *site.statsYAML", "into a mapping", "into *site.groupYAML", "into a mapping",
		"into []site.axisYAML", "into a list of axes", "into []site.bandYAML", "into a list of state bands",
	)
	return r.Replace(s)
}

// ── building and checking ───────────────────────────────────

//go:embed presets.yaml
var builtinPresetsYAML []byte

// builtinPresets are decoded once; a bad built-in is a programming error.
// They are decoded in init, after the package's variables are set: their
// decoding reads some (jsTemplate), which Go's ordering of the variables
// can't see through UnmarshalYAML.
var builtinPresets orderedMap[itemYAML]

func init() {
	if err := yaml.Unmarshal(builtinPresetsYAML, &builtinPresets); err != nil {
		panic("site: built-in presets: " + err.Error())
	}
}

func isBuiltin(name string) bool { _, ok := builtinPresets.Vals[name]; return ok }

// BuiltinPresets lists the built-in preset names, sorted.
func BuiltinPresets() []string {
	names := append([]string(nil), builtinPresets.Keys...)
	sort.Strings(names)
	return names
}

// panelYAML is one panel: a list of sections, or a mapping with buttons.
type panelYAML struct {
	Sections []sectionYAML
	Buttons  []buttonYAML `yaml:"buttons"`
	sidebar  bool         // written as a mapping
	line     int
	keys     map[string]int
}

func (p *panelYAML) UnmarshalYAML(n *yaml.Node) error {
	p.line = n.Line
	if n.Kind == yaml.SequenceNode {
		return n.Decode(&p.Sections)
	}
	if n.Kind != yaml.MappingNode {
		return lineErr{n.Line, "a panel is a list of sections, or a mapping with buttons"}
	}
	type plain struct {
		Buttons []buttonYAML `yaml:"buttons"`
	}
	var v plain
	keys, err := strictDecode(n, &v, "a panel")
	if err != nil {
		return err
	}
	p.Buttons, p.sidebar, p.keys = v.Buttons, true, keys
	return nil
}

// columnYAML is a page's column: a list of sections, or a mapping of its
// width and sections.
type columnYAML struct {
	Sections []sectionYAML
	Width    *lengthYAML
	line     int
	keys     map[string]int
}

func (c *columnYAML) UnmarshalYAML(n *yaml.Node) error {
	c.line = n.Line
	if n.Kind == yaml.SequenceNode {
		return n.Decode(&c.Sections)
	}
	if n.Kind != yaml.MappingNode {
		return lineErr{n.Line, "a column is a list of sections, or a mapping with width and sections"}
	}
	type plain struct {
		Width    *lengthYAML   `yaml:"width"`
		Sections []sectionYAML `yaml:"sections"`
	}
	var v plain
	keys, err := strictDecode(n, &v, "a column")
	if err != nil {
		return err
	}
	c.Sections, c.Width, c.keys = v.Sections, v.Width, keys
	return nil
}

// buttonYAML is one button of a sidebar panel.
type buttonYAML struct {
	Name         *string           `yaml:"name"`
	ShortName    *string           `yaml:"short_name"`
	Control      string            `yaml:"control"`
	ShowName     *bool             `yaml:"show_name"`
	ShowState    *bool             `yaml:"show_state"`
	StateContent stringList        `yaml:"state_content"`
	TapAction    *actionYAML       `yaml:"tap_action"`
	Color        *stateColorYAML   `yaml:"color"`
	TextColor    *stateColorYAML   `yaml:"text_color"`
	Entity       string            `yaml:"entity"`
	States       map[string]string `yaml:"states"`
	line         int
	keys         map[string]int
	tpls         map[string]rawTemplate // its name's, short name's and states' words' templates
}

func (bt *buttonYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain buttonYAML
	var tpls map[string]rawTemplate
	if n.Kind == yaml.MappingNode {
		tpls = takeTemplates(n, "", "name", "short_name")
		if st := valueAt(n, "states"); st != nil && st.Kind == yaml.MappingNode {
			var words []string
			for i := 0; i+1 < len(st.Content); i += 2 {
				words = append(words, st.Content[i].Value)
			}
			tpls = joinRaw(tpls, takeTemplates(st, "states.", words...))
		}
	}
	keys, err := strictDecode(n, (*plain)(bt), "a button")
	if err != nil {
		return err
	}
	bt.line, bt.keys, bt.tpls = n.Line, keys, tpls
	return nil
}

type builder struct {
	looks   map[string]ButtonLook // each control's own look, by id
	errs    *Errors
	warns   []Problem
	presets map[string]itemYAML
	img     *imageFiles // pictures' image files
	vars    Variables   // the variables in scope, for its settings' templates
	// resolving: the builder rebuilds an element from its templates'
	// results (Elem.Resolve), and parses no templates.
	resolving bool
	ctlEntity map[string]string // each control's entity, by id
	// seen are the templates the build looked at, taken or refused, as
	// the file writes them: any other in the file is structural
	// (structure.go).
	seen map[string]bool
}

// saw notes that the build looked at template src.
func (b *builder) saw(src string) {
	if b.seen == nil {
		b.seen = map[string]bool{}
	}
	b.seen[src] = true
}

func (b *builder) add(line int, format string, a ...any) {
	b.errs.Problems = append(b.errs.Problems, Problem{line, fmt.Sprintf(format, a...)})
}

func (b *builder) warn(line int, format string, a ...any) {
	b.warns = append(b.warns, Problem{line, fmt.Sprintf(format, a...)})
}

func build(f *fileYAML, errs *Errors, img *imageFiles) *Site {
	b := &builder{errs: errs, presets: map[string]itemYAML{}, img: img}
	for _, k := range builtinPresets.Keys {
		b.presets[k] = builtinPresets.Vals[k]
	}
	for _, k := range f.Presets.Keys {
		p := f.Presets.Vals[k]
		line := f.Presets.Lines[k]
		switch {
		case !idRe.MatchString(k):
			b.add(line, "preset name %q: use lower-case letters, digits and _", k)
		case isBuiltin(k):
			b.add(line, "preset %q is already a built-in preset; choose another name", k)
		case p.Entity != "" || len(p.Preset) > 0:
			b.add(p.line, "preset %q: a preset cannot set entity or preset", k)
		}
		b.shortName(p.ShortName, at(p.keys, "short_name", p.line))
		b.presets[k] = p
	}

	s := &Site{Label: f.Title, Named: f.Title != "", Alert: AlertFollow}
	if s.Label == "" {
		s.Label = defaultLabel
	}
	switch Alert(f.Alert) {
	case "", AlertFollow:
	case AlertIgnore:
		s.Alert = AlertIgnore
	default:
		b.add(f.keys["alert"], "alert %q: use follow or ignore", f.Alert)
	}
	s.Variables = b.variables(f.Variables, nil, "")
	b.vars = s.Variables
	siteTpl := b.slot(&s.Fields, "site", f.Title, at(f.keys, "title", f.line))
	if siteTpl {
		s.Label = defaultLabel
	}
	s.Overlay = b.overlay(f.Overlay)
	s.Theme = b.theme(f.Theme, s.Variables, "")

	ctlIDs := map[string]bool{}
	b.looks, b.ctlEntity = map[string]ButtonLook{}, map[string]string{}
	for _, id := range f.Controls.Keys {
		c := f.Controls.Vals[id]
		ctl := b.control(id, f.Controls.Lines[id], c)
		ctlIDs[id] = true
		b.looks[id] = ctl.Look
		b.ctlEntity[id] = ctl.Entity
		s.Controls = append(s.Controls, ctl)
	}

	var panels []Panel
	for _, py := range f.Panels {
		var pn Panel
		switch {
		case py.sidebar && len(py.Buttons) == 0:
			b.add(py.line, "a sidebar panel needs buttons: a list of controls, pages and labels")
		case !py.sidebar && len(py.Sections) == 0:
			b.add(py.line, "a panel needs at least one section")
		}
		for _, sy := range py.Sections {
			pn.Sections = append(pn.Sections, b.section(sy, ctlIDs))
		}
		for _, by := range py.Buttons {
			pn.Buttons = append(pn.Buttons, b.button(by, ctlIDs))
		}
		panels = append(panels, pn)
	}

	slugs := map[string]int{}
	for _, py := range f.Pages {
		p := Page{Slug: py.Path, Title: py.Title, Banner: py.Banner, Screen: DefaultScreen, Panels: panels, Theme: s.Theme}
		p.Variables = b.variables(py.Variables, s.Variables, fmt.Sprintf("page %q", py.Path))
		b.vars = p.Variables // the page's templates read its variables
		if py.Theme.set {
			p.Theme = b.theme(py.Theme, p.Variables, fmt.Sprintf("page %q", py.Path))
		}
		if py.Screen != "" && !b.slot(&p.Layout, "screen", py.Screen, at(py.keys, "screen", py.line)) {
			if sc, ok := parseScreen(py.Screen); ok {
				p.Screen = sc
			} else {
				b.add(at(py.keys, "screen", py.line), "page %q: screen %q: give the width and height in pixels, like 1280x800, from %v to %v",
					py.Path, py.Screen, MinScreen, MaxScreen)
			}
		}
		switch {
		case py.Path == "":
			b.add(py.line, "page needs a path (its address in the site, e.g. ops)")
		case !slugRe.MatchString(py.Path):
			b.add(py.line, "page path %q: use lower-case letters, digits and -", py.Path)
		case reserved[py.Path]:
			b.add(py.line, "page path %q is reserved for the server; choose another", py.Path)
		case slugs[py.Path] > 0:
			b.add(py.line, "page path %q is used twice (first at line %d)", py.Path, slugs[py.Path])
		}
		slugs[py.Path] = py.line
		if py.Title == "" {
			b.add(py.line, "page %q needs a title", py.Path)
		}
		if b.slot(&p.Fields, "title", py.Title, at(py.keys, "title", py.line)) {
			p.Title = py.Path
		}
		if b.slot(&p.Fields, "banner", py.Banner, at(py.keys, "banner", py.line)) {
			p.Banner = ""
		}
		if py.Banner == "" {
			p.Banner, p.AutoBanner = DefaultBanner(f.Title, p.Title), true
			if siteTpl {
				p.Banner = DefaultBanner(s.Label, p.Title)
			}
		}
		for _, pl := range py.QuickActions {
			id := pl.Control
			if !ctlIDs[id] {
				b.add(at(py.keys, "quick_actions", py.line), "page %q: quick action %q is not a control defined under controls%s", py.Path, id, suggest(id, ctlIDs))
			}
			if line, ok := pl.keys["rounded"]; ok {
				b.add(line, "rounded applies to a control in a controls section's groups; quick actions are rounded at both ends")
			}
			p.Controls = append(p.Controls, b.placed(pl))
		}
		if len(py.Columns) == 0 {
			b.add(py.line, "page %q has no columns", py.Path)
		}
		for _, col := range py.Columns {
			if len(col.Sections) == 0 {
				b.add(col.line, "page %q: a column needs sections", py.Path)
			}
			var cs []Section
			for _, sy := range col.Sections {
				cs = append(cs, b.section(sy, ctlIDs))
			}
			p.Cols = append(p.Cols, cs)
			width, _ := b.length(&p.Layout, fmt.Sprintf("columns.%d.width", len(p.ColWidths)), col.Width, "200 or 12rem")
			p.ColWidths = append(p.ColWidths, width)
		}
		if wraps, row := ColumnsWrap(p); wraps {
			b.warn(at(py.keys, "columns", py.line), "page %q: its columns don't fit side by side on its %v screen, which leaves them about %.0fpx with its panels: the last ones wrap below, and may be cut off. Give columns a width (a column can be { width: 200, sections: [...] }; 400 without one)", py.Path, p.Screen, row)
		}
		s.Pages = append(s.Pages, p)
	}
	b.vars = s.Variables
	pageSlugs := map[string]bool{}
	for slug := range slugs {
		pageSlugs[slug] = true
	}
	// The frame's sidebar: a block for each page, or the site file's
	// buttons, each at least MinButton tall on every page's screen.
	if f.Sidebar != nil {
		line := at(f.keys, "sidebar", f.line)
		if len(f.Sidebar) == 0 {
			b.add(line, "sidebar needs buttons: page links, controls, entities and labels; leave it out for a block for each page")
		}
		s.Sidebar = []Button{}
		for _, by := range f.Sidebar {
			s.Sidebar = append(s.Sidebar, b.button(by, ctlIDs))
		}
		linked, any := map[string]bool{}, false
		for _, bs := range append(panelButtons(panels), s.Sidebar) {
			for _, bt := range bs {
				linked[bt.Page] = true
				any = any || bt.Nav // a template may link any page
			}
		}
		for _, p := range s.Pages {
			if !linked[p.Slug] && !any {
				b.warn(line, "page %q has no link in the sidebar or a sidebar panel, so a console can reach it only by its address: add { tap_action: { action: navigate, navigation_path: /%s } }", p.Slug, p.Slug)
			}
		}
	}
	if len(s.Pages) > 0 {
		short := s.Pages[0]
		for _, p := range s.Pages {
			if SidebarFits(p.Screen) < SidebarFits(short.Screen) {
				short = p
			}
		}
		fit := SidebarFits(short.Screen)
		switch {
		case s.Sidebar != nil && len(s.Sidebar) > fit:
			b.add(f.Sidebar[fit].line, "the sidebar has %d buttons: page %q's %v screen holds %d, each at least %dpx. Take some out, or move them to a sidebar panel",
				len(s.Sidebar), short.Slug, short.Screen, fit, MinButton)
		case s.Sidebar == nil && len(s.Pages) > fit:
			b.add(f.Pages[fit].line, "too many pages: the sidebar has a block for each, and page %q's %v screen holds %d, each at least %dpx. Take some out, or write the sidebar (sidebar:) and link the pages from sidebar panels",
				short.Slug, short.Screen, fit, MinButton)
		}
	}
	// Entity buttons have live slots of their own, numbered across the
	// panels and the sidebar.
	k := 0
	for _, bs := range append(panelButtons(panels), s.Sidebar) {
		for j := range bs {
			if bs[j].Entity != "" {
				bs[j].StateID = fmt.Sprintf("state-%d", k)
				k++
			}
		}
	}
	// A sidebar panel's buttons share its height, as tall as the screen less
	// the body's top padding; on the shortest page's screen they must fit.
	for i, pn := range panels {
		if len(pn.Buttons) == 0 || len(s.Pages) == 0 {
			continue
		}
		short := s.Pages[0]
		for _, p := range s.Pages {
			if p.Screen.H < short.Screen.H {
				short = p
			}
		}
		if fit := (short.Screen.H - 10) / MinButton; len(pn.Buttons) > fit {
			b.warn(f.Panels[i].line, "a sidebar panel of %d buttons: page %q's %v screen holds %d, each at least %dpx; the rest are cut off. Take some out, or move them to a second panel",
				len(pn.Buttons), short.Slug, short.Screen, fit, MinButton)
		}
	}
	for _, bs := range append(panelButtons(panels), s.Sidebar) {
		for _, bt := range bs {
			if bt.Page != "" && !pageSlugs[bt.Page] {
				b.add(bt.Line, "button: navigation_path /%s is not one of the pages%s", bt.Page, suggest(bt.Page, pageSlugs))
			}
		}
	}
	for _, pc := range s.pictures() {
		if pc.Page != "" && !pageSlugs[pc.Page] {
			b.add(pc.Line, "picture: navigation_path /%s is not one of the pages%s", pc.Page, suggest(pc.Page, pageSlugs))
		}
	}
	s.shapeProfiles()
	s.Warnings = append(b.warns, designWarnings(f, s)...)
	if len(img.byName) > 0 {
		s.Images = img.byName
	}
	s.seen = b.seen
	return s
}

// panelButtons is each sidebar panel's buttons.
func panelButtons(panels []Panel) [][]Button {
	var bs [][]Button
	for _, pn := range panels {
		if pn.Buttons != nil {
			bs = append(bs, pn.Buttons)
		}
	}
	return bs
}

// entityLook is an entity button's look before its settings: its name and
// its state.
var entityLook = ButtonLook{ShowName: true, ShowState: true}

// button builds one sidebar button; page links are checked once the pages
// are known.
func (b *builder) button(by buttonYAML, ctlIDs map[string]bool) Button {
	var etpl *Template
	if by.Entity != "" {
		var ok bool
		by.Entity, etpl, ok = b.entity(by.Entity, at(by.keys, "entity", by.line))
		if !ok {
			b.add(at(by.keys, "entity", by.line), "entity %q: a Home Assistant entity id, like binary_sensor.deck_motion", by.Entity)
		}
	}
	bt := Button{Line: by.line, Control: by.Control, Entity: by.Entity, EntityTpl: etpl, States: by.States}
	if by.Name != nil {
		bt.Label = *by.Name
	}
	bt.Short = b.shortName(by.ShortName, at(by.keys, "short_name", by.line))
	if a := by.TapAction; a != nil {
		switch a.Action {
		case "navigate":
			bt.Page = b.navigate(&bt.Fields, a, "")
			bt.Nav = bt.Fields["navigation_path"].Source != ""
		case "none":
		case "":
			b.add(a.line, "tap_action needs an action: navigate, with navigation_path, for a page link")
		default:
			b.add(at(a.keys, "action", a.line), "a panel button's tap_action is navigate, to a page (or none); for anything else, define a control and name it with control")
		}
		for _, k := range []string{"perform_action", "data", "target"} {
			if l, ok := a.keys[k]; ok {
				b.add(l, "%s is for a control's perform-action: a panel button links to a page", k)
			}
		}
		b.noConfirm(a, "a panel button")
	}
	if by.Control != "" && by.TapAction != nil {
		b.add(by.line, "a button is a control or a page link, not both: a control's action is set under controls")
	}
	for _, k := range []string{"name", "short_name"} {
		if line, ok := by.keys[k]; ok && by.Control != "" {
			b.add(line, "a control button shows its control's %s; set it under controls", strings.ReplaceAll(k, "_", " "))
		}
	}
	if by.Entity != "" {
		if by.Control != "" || by.TapAction != nil {
			b.add(by.line, "a button shows an entity's state, presses a control or links to a page: one of them")
		}
	} else if line, ok := by.keys["states"]; ok {
		b.add(line, "states are the words for an entity button's states: give it an entity")
	}
	switch {
	case by.Control != "":
		bt.Look = b.buttonLook(b.looks[by.Control], b.ctlEntity[by.Control], by.ShowName, by.ShowState, by.StateContent, by.Color, by.TextColor, by.keys)
	case by.Entity != "":
		bt.Look = b.buttonLook(entityLook, by.Entity, by.ShowName, by.ShowState, by.StateContent, by.Color, by.TextColor, by.keys)
		bt.Fields = b.fields(by.tpls, by.Entity, "")
	default:
		for _, k := range []string{"show_name", "show_state", "state_content"} {
			if line, ok := by.keys[k]; ok {
				b.add(line, "%s is for a control or an entity button: a page link or a label shows its name", k)
			}
		}
		for k, t := range b.fields(by.tpls, "", "") { // its name: a live slot
			if bt.Fields == nil {
				bt.Fields = Fields{}
			}
			bt.Fields[k] = t
		}
	}
	if by.Control != "" && !ctlIDs[by.Control] {
		b.add(at(by.keys, "control", by.line), "control %q is not defined under controls%s", by.Control, suggest(by.Control, ctlIDs))
	}
	for _, c := range []struct {
		v   *stateColorYAML
		dst *string
	}{{by.Color, &bt.Color}, {by.TextColor, &bt.TextColor}} {
		if c.v == nil || by.Control != "" || by.Entity != "" {
			continue
		}
		if len(c.v.tpls) > 0 {
			for _, r := range c.v.tpls {
				b.saw(r.src)
			}
			b.add(c.v.line, "a page link's or a label's colors take no templates; a control's or an entity button's do")
			continue
		}
		if c.v.one != nil {
			*c.dst = b.color(c.v.line, *c.v.one)
		} else {
			b.add(c.v.line, "a page link or a label has one color; active, inactive and unavailable are for a control or an entity button")
		}
	}
	return bt
}

// placed is a control in a place: its own look, with what the place sets.
func (b *builder) placed(pl placeYAML) Placed {
	p := Placed{ID: pl.Control, Look: b.buttonLook(b.looks[pl.Control], b.ctlEntity[pl.Control], pl.ShowName, pl.ShowState, pl.StateContent, pl.Color, pl.TextColor, pl.keys)}
	if pl.Rounded != nil {
		p.Rounded = b.rounded(*pl.Rounded, at(pl.keys, "rounded", pl.line))
	}
	return p
}

// rounded checks a pill's rounded setting: one of PillRounded.
func (b *builder) rounded(v string, line int) string {
	if !slices.Contains(PillRounded, v) {
		b.add(line, "rounded %q: write one of %s", v, strings.Join(PillRounded, ", "))
		return ""
	}
	return v
}

// shortName checks a short name written at line: a short name that is
// empty is an error. It is the short name, or "" for none.
func (b *builder) shortName(v *string, line int) string {
	if v == nil {
		return ""
	}
	if strings.TrimSpace(*v) == "" {
		b.add(line, "short_name is empty: write the short form the console shows in place of the name, such as ENG LTS, or leave short_name out")
	}
	return *v
}

// timeContent are Home Assistant's tile card's state_content times.
var timeContent = map[string]bool{"last_changed": true, "last-changed": true, "last_updated": true, "last-updated": true}

// buttonLook is base with the show_name, show_state and state_content written
// (keys): state_content shows the state unless show_state says not.
func (b *builder) buttonLook(base ButtonLook, entity string, name, state *bool, content stringList, color, text *stateColorYAML, keys map[string]int) ButtonLook {
	l := base
	if name != nil {
		l.ShowName = *name
	}
	if state != nil {
		l.ShowState = *state
	}
	l.Color, l.Fields = b.stateColors(l.Color, l.Fields, color, "color", false, entity)
	l.Text, l.Fields = b.stateColors(l.Text, l.Fields, text, "text_color", true, entity)
	line, ok := keys["state_content"]
	if !ok {
		return l
	}
	switch {
	case state != nil && !*state:
		b.add(line, "state_content is what the state shows: with show_state: false nothing shows it")
	case state == nil:
		l.ShowState = true
	}
	if len(content) == 0 {
		b.add(line, "state_content needs state, or an attribute's name such as brightness")
	}
	for _, c := range content {
		switch {
		case c == "state":
		case timeContent[c]:
			b.add(line, "state_content %s: a button shows no times; use state or an attribute's name", c)
		case !idRe.MatchString(c):
			b.add(line, "state_content %q: state, or an attribute's name such as brightness", c)
		}
	}
	l.StateContent = []string(content)
	return l
}

// parseScreen reads a page's screen, WIDTHxHEIGHT, within the size limits.
func parseScreen(v string) (Screen, bool) {
	m := screenRe.FindStringSubmatch(v)
	if m == nil {
		return Screen{}, false
	}
	w, _ := strconv.Atoi(m[1])
	h, _ := strconv.Atoi(m[2])
	sc := Screen{w, h}
	return sc, w >= MinScreen.W && h >= MinScreen.H && w <= MaxScreen.W && h <= MaxScreen.H
}

func (b *builder) control(id string, line int, c ctlYAML) Control {
	entityOK := true
	if c.Entity != "" {
		c.Entity, c.entityTpl, entityOK = b.entity(c.Entity, at(c.keys, "entity", c.line))
	}
	ctl := Control{Line: line, ID: id, Label: c.Name, Entity: c.Entity, EntityTpl: c.entityTpl}
	ctl.Short = b.shortName(c.ShortName, at(c.keys, "short_name", c.line))
	if !idRe.MatchString(id) {
		b.add(line, "control id %q: use lower-case letters, digits and _", id)
	}
	ctl.Fields = b.fields(c.tpls, c.Entity, "")
	if sc := c.StateClassification; sc != nil {
		for k, t := range b.fields(sc.tpls, c.Entity, "state_classification.") {
			if ctl.Fields == nil {
				ctl.Fields = Fields{}
			}
			ctl.Fields[k] = t
		}
	}
	if _, ok := ctl.Fields["name"]; c.Name == "" && !ok {
		b.add(c.line, "control %q needs a name", id)
	}
	domain := ""
	switch {
	case c.entityTpl != nil: // the entity a press acts on: its domain then
	case c.Entity == "" || !entityOK:
		b.add(c.line, "control %q needs an entity id like light.porch (got %q)", id, c.Entity)
	default:
		domain = c.Entity[:strings.IndexByte(c.Entity, '.')]
	}
	class := Classification{}
	if sc := c.StateClassification; sc != nil {
		class.Active, class.Inactive = toSet(sc.Active), toSet(sc.Inactive)
		switch sc.Else {
		case "", "inactive":
		case "active":
			class.ElseActive = true
		default:
			b.add(at(sc.keys, "else", sc.line), "state_classification else %q: a control is lit or not, so active or inactive", sc.Else)
		}
	}
	ctl.ActiveWhen = class.IsActive
	ctl.Look = b.buttonLook(DefaultButtonLook, c.Entity, c.ShowName, c.ShowState, c.StateContent, c.Color, c.TextColor, c.keys)

	a := c.TapAction
	if a == nil {
		a = &actionYAML{Action: "toggle"}
	}
	for _, k := range []string{"navigation_path"} {
		if l, ok := a.keys[k]; ok && a.Action != "navigate" {
			b.add(l, "%s is for a navigate action", k)
		}
	}
	switch a.Action {
	case "toggle":
		ctl.Press, ctl.Domain = PressToggle, domain
		for _, k := range []string{"perform_action", "data", "target"} {
			if l, ok := a.keys[k]; ok {
				b.add(l, "%s is for a perform-action; toggle acts on the control's entity", k)
			}
		}
	case "perform-action":
		ctl.Press = PressAction
		name := a.PerformAction
		raw := map[string]rawTemplate{}
		if _, isTpl, _ := ParseTemplate(name, "", 0); isTpl {
			raw["perform_action"] = rawTemplate{name, at(a.keys, "perform_action", a.line)}
		} else {
			d, sv, ok := strings.Cut(name, ".")
			if !ok || !idRe.MatchString(d) || !idRe.MatchString(sv) {
				b.add(a.line, "tap_action needs perform_action: the action to run, as domain.action, like light.turn_on")
			}
			ctl.Domain, ctl.Service = d, sv
		}
		ctl.Data = a.Data
		ctl.Data, _ = jsonable(ctl.Data).(map[string]any)
		dataLine := at(a.keys, "data", a.line)
		eachTemplate(ctl.Data, "data", func(path, src string) { raw[path] = rawTemplate{src, dataLine} })
		if t := a.Target; t != nil {
			ctl.Target = map[string]any{}
			for k, v := range map[string]stringList{"entity_id": t.EntityID, "device_id": t.DeviceID, "area_id": t.AreaID, "floor_id": t.FloorID, "label_id": t.LabelID} {
				if len(v) > 0 {
					ctl.Target[k] = []string(v)
				}
				for i, x := range v {
					if _, isTpl, _ := ParseTemplate(x, "", 0); isTpl {
						raw[fmt.Sprintf("target.%s.%d", k, i)] = rawTemplate{x, at(a.keys, "target", a.line)}
					}
				}
			}
		}
		ctl.Call = b.fields(raw, c.Entity, "tap_action ")
	case "none":
		ctl.Press = PressNone
	case "navigate":
		b.add(at(a.keys, "action", a.line), "a control acts on its entity; a page link is a panel button: { name: …, tap_action: { action: navigate, navigation_path: /slug } }")
	case "":
		b.add(a.line, "tap_action needs an action: toggle, perform-action or none")
	default:
		if why, ok := refusedActions[a.Action]; ok {
			b.add(at(a.keys, "action", a.line), "tap_action %s: %s; use toggle, perform-action or none", a.Action, why)
		} else {
			acts := []string{"toggle", "perform-action", "none"}
			b.add(at(a.keys, "action", a.line), "tap_action %q: use toggle, perform-action or none%s", a.Action, suggest(a.Action, toSet(acts)))
		}
	}
	ctl.Confirm = b.confirm(a, ctl.Press)
	return ctl
}

// confirm reads a control's tap_action's confirmation; nil when a press
// acts at once.
func (b *builder) confirm(a *actionYAML, press Press) *Confirm {
	cy := a.Confirmation
	if cy == nil || !cy.on {
		return nil
	}
	if press == PressNone {
		b.add(cy.line, "confirmation: an action of none does nothing to ask about")
		return nil
	}
	c := &Confirm{Text: strings.TrimSpace(cy.Text)}
	if _, ok := cy.keys["text"]; ok && c.Text == "" {
		b.add(at(cy.keys, "text", cy.line), "confirmation text: the question, like Open the garage door?; leave text out for one that names the action")
	}
	if _, ok := cy.keys["exemptions"]; ok && len(cy.Exemptions) == 0 {
		b.add(at(cy.keys, "exemptions", cy.line), "confirmation exemptions: a list of { user: <Home Assistant user id> }")
	}
	for _, e := range cy.Exemptions {
		if strings.TrimSpace(e.User) == "" {
			b.add(e.line, "a confirmation's exemption needs a user: a Home Assistant user's id (Settings → People → Users)")
			continue
		}
		c.Exempt = append(c.Exempt, strings.TrimSpace(e.User))
	}
	return c
}

// noConfirm refuses a confirmation on a tap_action that only opens a
// page, what is what has it.
func (b *builder) noConfirm(a *actionYAML, what string) {
	if l, ok := a.keys["confirmation"]; ok {
		b.add(l, "confirmation is for a control's action: %s only opens a page, which asks nothing", what)
	}
}

// SectionKinds are the section kinds, in documentation order.
var SectionKinds = []string{KindCells, KindBars, KindMeters, KindReadouts, KindCascade, KindControls, KindChart, KindSlider, KindPicture, KindWeather}

// sectionFields are the settings each section kind takes (besides kind).
var sectionFields = map[string][]string{
	KindCells:    {"heading", "items", "columns"},
	KindBars:     {"heading", "items"},
	KindMeters:   {"heading", "items"},
	KindReadouts: {"heading", "items", "color"},
	KindCascade:  {"heading", "items"},
	KindControls: {"heading", "groups", "columns", "color"},
	KindChart:    {"heading", "chart_type", "graph_span", "refresh", "height", "yaxis", "state_bands", "style", "sources"},
	KindSlider:   {"heading", "height", "width", "refresh", "entity", "preset", "component", "control", "style", "text", "ranges_attribute", "state_attribute"},
	KindPicture:  {"heading", "image", "image_entity", "alt_text", "frame", "height", "width", "fit_mode", "inline", "tap_action"},
	KindWeather:  {"heading", "entity", "show", "condition", "alert", "latitude", "longitude"},
}

// itemFields are the item settings each section kind uses: for a chart, its
// sources' (sourceYAML), by their item names.
var itemFields = map[string][]string{
	KindCells:    {"name", "short_name", "unit", "float_precision", "states", "animations", "rounded"},
	KindCascade:  {"unit", "float_precision", "states", "animations"},
	KindBars:     {"name", "short_name", "max", "unit", "float_precision", "color"},
	KindMeters:   {"name", "short_name", "min", "max", "unit", "float_precision", "segment_count", "segments"},
	KindReadouts: {"name", "short_name", "min", "max", "unit", "float_precision", "segments", "states"},
	KindChart: {"name", "unit", "float_precision", "color", "type", "curve", "stroke_width", "stroke_dash", "opacity",
		"statistics", "group_by", "states", "min_duration", "yaxis_id", "path", "feeds", "part_of"},
}

func (b *builder) section(sy sectionYAML, ctlIDs map[string]bool) Section {
	sec := Section{Heading: sy.Heading, Kind: sy.Type, PillCols: sy.Columns}
	if b.slot(&sec.Head, "heading", sy.Heading, at(sy.keys, "heading", sy.line)) {
		sec.Heading = ""
	}
	allowed, ok := sectionFields[sy.Type]
	switch {
	case ok:
	case sy.Type == "":
		b.add(sy.line, "a section needs a type: one of %s", strings.Join(SectionKinds, ", "))
		return sec
	case strings.HasPrefix(sy.Type, "custom:lcards-"):
		b.add(at(sy.keys, "type", sy.line), "section type %q: Duotronic LCARS draws LCARdS's chart and slider cards (custom:lcards-chart, custom:lcards-slider); for LCARdS's other cards, use one of %s", sy.Type, strings.Join(SectionKinds, ", "))
		return sec
	default:
		b.add(at(sy.keys, "type", sy.line), "section type %q: use one of %s%s", sy.Type, strings.Join(SectionKinds, ", "), suggest(sy.Type, toSet(SectionKinds)))
		return sec
	}
	if sy.Slider != nil {
		sec.Slider = b.slider(sy.Slider, &sec.Layout)
		b.refresh(&sec, sy.Slider.Refresh, at(sy.Slider.keys, "refresh", sy.Slider.line))
		return sec
	}
	if sy.Weather != nil {
		sec.Weather = b.weather(sy.Weather)
		return sec
	}
	for k, line := range sy.keys {
		if k == "items" && sy.Type == KindChart {
			b.add(line, "a chart lists sources, as LCARdS's chart card does: write sources")
		} else if k != "type" && !contains(allowed, k) {
			b.add(line, "%q does not apply to a %s section (it uses: %s)", k, sy.Type, strings.Join(allowed, ", "))
		}
	}
	if sec.PillCols == 2 {
		sec.PillCols = 0 // the default
	}
	if line, ok := sy.keys["columns"]; ok && (sy.Columns < 1 || sy.Columns > 3) {
		b.add(line, "columns must be 1, 2 or 3")
	}
	if line, ok := sy.keys["color"]; ok && !b.slot(&sec.Head, "color", sy.Color, line) {
		sec.Color = b.color(line, sy.Color)
	}

	if sy.Type == KindPicture {
		sec.Picture = b.picture(sy, &sec.Layout)
		return sec
	}
	if sy.Type == KindControls {
		if len(sy.Groups) == 0 {
			b.add(sy.line, "a controls section needs groups: a list of lists of control ids")
		}
		for _, g := range sy.Groups {
			if len(g) == 0 {
				b.add(sy.line, "controls section %q has an empty group", sy.Heading)
			}
			var placed []Placed
			for _, pl := range g {
				if !ctlIDs[pl.Control] {
					b.add(at(sy.keys, "groups", sy.line), "control %q is not defined under controls%s", pl.Control, suggest(pl.Control, ctlIDs))
				}
				placed = append(placed, b.placed(pl))
			}
			sec.Groups = append(sec.Groups, placed)
		}
		return sec
	}
	if sy.Type == KindChart {
		if len(sy.Sources) == 0 {
			b.add(sy.line, "chart section %q has no sources", sy.Heading)
		}
		for _, src := range sy.Sources {
			if p := src.FloatPrecision; p != nil && (*p < 0 || *p > 6) {
				b.add(at(src.keys, "float_precision", src.line), "float_precision must be 0–6")
				src.FloatPrecision = nil
			}
			e := b.elem(sy.Type, src.item())
			e.Series.Draw = src.States.draw
			sec.Elems = append(sec.Elems, e)
		}
		sec.Chart, sec.Fields = b.chart(sy, sec.Elems, &sec.Layout)
		b.refresh(&sec, sy.Refresh, at(sy.keys, "refresh", sy.line))
		return sec
	}
	if len(sy.Items) == 0 {
		b.add(sy.line, "%s section %q has no items", sy.Type, sy.Heading)
	}
	for _, it := range sy.Items {
		sec.Elems = append(sec.Elems, b.elem(sy.Type, it))
	}
	return sec
}

// statesToken is LCARdS's token for another entity's state or attribute,
// {states.domain.object_id.state} or {states.domain.object_id.attributes.name}.
// Its groups are the entity ("" when the token doesn't name one), "state"
// when it reads the state, and the attribute it reads. statesIndex is a
// template's states['entity'].
var (
	statesToken = regexp.MustCompile(`\{\s*states\.(?:([a-z_]+\.[a-z0-9_]+)\.(?:(state)\b|attributes\.(\w+))?)?`)
	statesIndex = regexp.MustCompile(`states\[\s*['"]([a-z_]+\.[a-z0-9_]+)['"]\s*\]`)
)

// eachString calls f with each string in v, a value decoded from YAML.
func eachString(v any, f func(string)) {
	switch v := v.(type) {
	case string:
		f(v)
	case map[string]any:
		for _, x := range v {
			eachString(x, f)
		}
	case []any:
		for _, x := range v {
			eachString(x, f)
		}
	}
}

// weather builds a weather section: its entity a weather entity, its
// parts WeatherParts in their order, all of them by default (the alert
// when it has one).
func (b *builder) weather(wy *weatherYAML) *Weather {
	w := &Weather{Line: wy.line, Entity: wy.Entity, Condition: "both", Layout: "scan", Animate: true, Clouds: "live"}
	if wy.Animate != nil {
		w.Animate = *wy.Animate
	}
	if line, ok := wy.keys["entity"]; !ok {
		b.add(wy.line, "a weather section needs an entity, like weather.home")
	} else if !entityRe.MatchString(wy.Entity) || domain(wy.Entity) != "weather" {
		b.add(line, "a weather section's entity is a weather entity, like weather.home (got %q)", wy.Entity)
	}
	if line, ok := wy.keys["condition"]; ok {
		if !contains(WeatherConditions, wy.Condition) {
			b.add(line, "condition %q: use %s%s", wy.Condition, strings.Join(WeatherConditions, ", "), suggest(wy.Condition, toSet(WeatherConditions)))
		} else {
			w.Condition = wy.Condition
		}
	}
	if line, ok := wy.keys["layout"]; ok {
		if !contains(WeatherLayouts, wy.Layout) {
			b.add(line, "layout %q: use %s%s", wy.Layout, strings.Join(WeatherLayouts, ", "), suggest(wy.Layout, toSet(WeatherLayouts)))
		} else {
			w.Layout = wy.Layout
		}
	}
	if l := wy.Height; l != nil {
		switch {
		case !l.ok:
			b.add(l.line, "height: write a number of pixels, or a length in px, rem, em or vh, like 320 or 16rem, up to %s", MaxLengths)
		case w.Layout != "profile":
			b.add(l.line, "height is the profile layout's picture's: it needs layout: profile")
		default:
			w.Height = l.css
		}
	}
	if line, ok := wy.keys["clouds"]; ok {
		if !contains(WeatherClouds, wy.Clouds) {
			b.add(line, "clouds %q: use %s%s", wy.Clouds, strings.Join(WeatherClouds, ", "), suggest(wy.Clouds, toSet(WeatherClouds)))
		} else {
			w.Clouds = wy.Clouds
		}
	}
	switch {
	case wy.Latitude != nil && wy.Longitude != nil:
		w.Lat, w.Lon, w.Where = *wy.Latitude, *wy.Longitude, true
		if w.Lat < -90 || w.Lat > 90 {
			b.add(wy.keys["latitude"], "latitude is -90 to 90 degrees, north positive")
		}
		if w.Lon < -180 || w.Lon > 180 {
			b.add(wy.keys["longitude"], "longitude is -180 to 180 degrees, east positive")
		}
	case wy.Latitude != nil || wy.Longitude != nil:
		b.add(wy.line, "give latitude and longitude together, or neither for Home Assistant's home")
	}
	if a := wy.Alert; a != nil {
		if _, ok := a.keys["entity"]; !ok {
			b.add(a.line, "a weather alert needs an entity: the sensor or binary sensor whose state or severity attribute gives the alert")
		} else if !entityRe.MatchString(a.Entity) {
			b.add(a.keys["entity"], "a weather alert's entity is an entity id, like sensor.weather_alerts (got %q)", a.Entity)
		}
		for _, k := range []struct{ key, path string }{{"severity_attribute", a.SeverityAttribute}, {"title_attribute", a.TitleAttribute}} {
			if k.path != "" && slices.Contains(strings.Split(k.path, "."), "") {
				b.add(a.keys[k.key], "%s is an attribute, or a path into one with a name or number between each dot, like Alerts.0.Event (got %q)", k.key, k.path)
			}
		}
		w.Alert = &WeatherAlert{Entity: a.Entity, Severity: a.SeverityAttribute, TitleAttr: a.TitleAttribute}
	}
	line, set := wy.keys["show"]
	if !set {
		for _, p := range WeatherParts {
			if p != "alert" || w.Alert != nil {
				w.Show = append(w.Show, p)
			}
		}
		return w
	}
	if len(wy.Show) == 0 {
		b.add(line, "show lists the parts to show: %s", strings.Join(WeatherParts, ", "))
	}
	for _, p := range wy.Show {
		if !contains(WeatherParts, p) {
			b.add(line, "show %q: use %s%s", p, strings.Join(WeatherParts, ", "), suggest(p, toSet(WeatherParts)))
		}
	}
	for _, p := range WeatherParts { // in their order
		if contains(wy.Show, p) {
			w.Show = append(w.Show, p)
		}
	}
	if w.Shows("alert") && w.Alert == nil {
		b.add(line, "show lists alert: give the section an alert, { entity: sensor.weather_alerts }")
	}
	return w
}

// slider builds a slider section: LCARdS's card config, checked as far as
// the site file goes (LCARdS checks the rest as it draws).
func (b *builder) slider(sy *sliderYAML, layout *Fields) *Slider {
	var etpl *Template
	if _, ok := sy.keys["entity"]; !ok {
		b.add(sy.line, "a slider section needs an entity, like light.bridge")
	} else {
		var ok bool
		sy.Entity, etpl, ok = b.entity(sy.Entity, sy.keys["entity"])
		if !ok {
			b.add(sy.keys["entity"], "a slider needs an entity id like light.bridge (got %q)", sy.Entity)
		}
	}
	sl := &Slider{Entity: sy.Entity, EntityTpl: etpl, Line: sy.line, Config: map[string]any{"entity": sy.Entity}}
	var raw map[string]rawTemplate
	if line, ok := sy.keys["preset"]; ok {
		if !contains(SliderPresets, sy.Preset) {
			b.add(line, "slider preset %q: use one of %s%s", sy.Preset, strings.Join(SliderPresets, ", "), suggest(sy.Preset, toSet(SliderPresets)))
		}
		sl.Config["preset"] = sy.Preset
	}
	if line, ok := sy.keys["component"]; ok {
		if !contains(SliderComponents, sy.Component) {
			b.add(line, "slider component %q: use one of %s%s", sy.Component, strings.Join(SliderComponents, ", "), suggest(sy.Component, toSet(SliderComponents)))
		}
		sl.Config["component"] = sy.Component
	}
	// A size written as a template takes the default until its result.
	if h, t := b.length(layout, "height", sy.Height, "60 or 4rem"); sy.Height != nil && !t {
		sl.Height = h
	} else {
		sl.Height = sliderHeight(sy.Preset, sy.Component)
	}
	if w, t := b.length(layout, "width", sy.Width, "120 or 8rem"); sy.Width != nil && !t {
		sl.Width = w
	} else {
		sl.Width = sliderWidth(sy.Preset)
	}
	if c := sy.Control; c != nil {
		ctl := map[string]any{}
		for k, v := range map[string]any{"min": c.Min, "max": c.Max, "step": c.Step, "locked": c.Locked, "live_update": c.LiveUpdate, "invert_value": c.InvertValue} {
			if _, ok := c.keys[k]; ok {
				ctl[k] = v
			}
		}
		if _, ok := c.keys["attribute"]; ok {
			ctl["attribute"] = c.Attribute
		}
		if c.Step != nil && *c.Step <= 0 {
			b.add(c.keys["step"], "control step must be more than 0")
		}
		if c.Min != nil && c.Max != nil && *c.Min == *c.Max {
			b.add(c.keys["max"], "control min and max are the same")
		}
		sl.Config["control"] = ctl
		raw = c.tpls
	}
	named := map[string]*SliderRead{}
	read := func(id string) *SliderRead {
		if named[id] == nil {
			named[id] = &SliderRead{}
		}
		return named[id]
	}
	for _, k := range []string{"style", "text"} {
		line, ok := sy.keys[k]
		if !ok {
			continue
		}
		v := map[string]map[string]any{"style": sy.Style, "text": sy.Text}[k]
		sl.Config[k] = jsonable(v)
		// Jinja2 is Home Assistant's to render: the server puts its result
		// in the config before each drawing. LCARdS runs the rest itself.
		eachTemplate(sl.Config[k], k, func(path, src string) {
			if isJinja(src) {
				if raw == nil {
					raw = map[string]rawTemplate{}
				}
				raw[path] = rawTemplate{src, line}
			}
		})
		eachString(sl.Config[k], func(s string) {
			if isJinja(s) {
				return
			}
			for _, m := range statesToken.FindAllStringSubmatch(s, -1) {
				if m[1] == "" {
					b.add(line, "%s: %q names no entity: write {states.domain.object_id.state}, like {states.sensor.demo_temperature.state}", k, m[0])
					continue
				}
				switch r := read(m[1]); {
				case m[2] != "":
					r.State = true
				case m[3] != "":
					r.Attributes = append(r.Attributes, m[3])
				default: // another field of the state object (last_changed …)
					r.All = true
				}
			}
			for _, m := range statesIndex.FindAllStringSubmatch(s, -1) {
				read(m[1]).All = true // a template may read any of it
			}
		})
	}
	delete(named, sy.Entity)
	if len(named) > 0 {
		sl.Reads = map[string]SliderRead{}
	}
	for id, r := range named {
		sl.States = append(sl.States, id)
		sort.Strings(r.Attributes)
		r.Attributes = slices.Compact(r.Attributes)
		sl.Reads[id] = *r
	}
	sort.Strings(sl.States)
	for k, v := range map[string]string{"ranges_attribute": sy.RangesAttribute, "state_attribute": sy.StateAttribute} {
		if _, ok := sy.keys[k]; ok {
			sl.Config[k] = v
		}
	}
	sl.Fields = b.fields(raw, sy.Entity, "")
	return sl
}

// sliderHeight is a slider's height when the site file doesn't give one:
// a row of pills', a bar's, a ring's, or an upright slider's.
func sliderHeight(preset, component string) string {
	switch {
	case strings.HasSuffix(preset, "ring") || component == "ring":
		return "14rem"
	case upright(preset):
		return "18rem"
	case strings.HasPrefix(preset, "pills-"):
		return "3rem" // the pills are a fixed row: a taller frame stands empty
	}
	return "5rem"
}

// sliderWidth is a slider's width when the site file doesn't give one: an
// upright slider's own, narrower than a column, or "" for the column's.
func sliderWidth(preset string) string {
	if upright(preset) {
		return "8rem"
	}
	return ""
}

// upright reports whether a preset draws an upright slider.
func upright(preset string) bool {
	return strings.Contains(preset, "vertical") || preset == "picard-gauge-column"
}

// jsonable is a decoded YAML value with every mapping's keys strings, as
// JSON (and LCARdS) has them.
func jsonable(v any) any {
	switch v := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[k] = jsonable(x)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(v))
		for k, x := range v {
			out[fmt.Sprint(k)] = jsonable(x)
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			out[i] = jsonable(x)
		}
		return out
	}
	return v
}

// chart builds a chart section's spec, its series from the built sources.
func (b *builder) chart(sy sectionYAML, elems []Elem, layout *Fields) (*chart.Spec, Fields) {
	sp := &chart.Spec{Type: chart.Line, Span: chart.DefaultSpan}
	if line, ok := sy.keys["chart_type"]; ok {
		switch {
		case contains([]string{"bar3D", "surface", "scatter3D"}, sy.ChartType):
			b.add(line, "chart_type %q: LCARdS's 3D charts need WebGL in the browser, so Duotronic LCARS can't draw them", sy.ChartType)
		case sy.ChartType == "timeline":
			b.add(line, `chart_type "timeline": LCARdS's timeline is rangeBar`)
		case sy.ChartType == "dial":
			b.add(line, `chart_type "dial": LCARdS's needle dial is gauge (and its rings radialBar)`)
		case !contains(chart.Types, sy.ChartType):
			b.add(line, "chart_type %q: use one of %s%s", sy.ChartType, strings.Join(chart.Types, ", "), suggest(sy.ChartType, toSet(chart.Types)))
		}
		sp.Type = sy.ChartType
	}
	if line, ok := sy.keys["graph_span"]; ok {
		d, err := chart.ParseDuration(sy.GraphSpan)
		if err != nil {
			b.add(line, "graph_span: %v", err)
		}
		sp.Span = d
	}
	sp.Height, _ = b.length(layout, "height", sy.Height, "200 or 12rem")
	value := chart.IsValue(sp.Type)
	// The settings (the section's and its style's) that don't apply to the type.
	style := sy.Style
	if style == nil {
		style = &styleYAML{line: sy.line}
	}
	applies := func(keys map[string]int, prefix string) {
		for k, l := range keys {
			if chart.Applies(chart.SettingTypes, k, sp.Type) {
				continue
			}
			switch types := chart.SettingTypes[k]; {
			case len(types) <= 2 && !contains(chart.CartesianTypes, types[0]):
				b.add(l, "%s%s applies to a %s chart only", prefix, k, strings.Join(types, " or "))
			case value:
				b.add(l, "%s%s does not apply to a %s chart, which shows each source's latest value", prefix, k, sp.Type)
			default:
				b.add(l, "%s%s does not apply to a %s chart", prefix, k, sp.Type)
			}
		}
	}
	applies(sy.keys, "")
	applies(style.keys, "style.")

	sp.Axes = b.axes(sy)
	raw := map[string]rawTemplate{}
	for i, y := range sy.YAxis {
		for k, r := range y.tpls {
			raw[fmt.Sprintf("yaxis.%d.%s", i, k)] = r
		}
	}
	if chart.Applies(chart.SettingTypes, "thresholds", sp.Type) {
		sp.ZeroLine = style.ZeroLine
		for i, t := range style.Thresholds {
			for k, r := range t.tpls {
				raw[fmt.Sprintf("style.thresholds.%d.%s", i, k)] = r
			}
			th := chart.Threshold{Label: t.Label, Dash: t.Dash}
			if _, ok := t.tpls["value"]; ok {
				// its template's result, when it has one
			} else if t.Value == nil {
				b.add(t.line, "a threshold needs a value")
			} else {
				th.Value = *t.Value
			}
			if t.Color != "" {
				th.Color = b.color(t.line, t.Color)
			}
			sp.Thresholds = append(sp.Thresholds, th)
		}
	}
	if style.Legend != nil {
		sp.Legend = style.Legend.Show
	}
	if sp.Type == chart.Gauge || sp.Type == chart.RadialBar {
		b.gaugeStyle(style, sp)
	}
	if r := style.Radar; r != nil {
		if r.Min != nil && r.Max != nil && *r.Max <= *r.Min {
			b.add(at(r.keys, "max", r.line), "max must be greater than min")
		}
		sp.RadarMin, sp.RadarMax = r.Min, r.Max
	}
	for _, bd := range sy.StateBands {
		sp.Bands = append(sp.Bands, b.band(bd))
	}

	rangeBar := sp.Type == chart.RangeBar
	need := chart.ArrayFuncs[sp.Type]
	for _, e := range elems {
		s := e.Series
		for k, l := range e.keys {
			if chart.Applies(chart.SourceSettingTypes, k, sp.Type) {
				continue
			}
			switch types := chart.SourceSettingTypes[k]; {
			case value:
				b.add(l, "%s does not apply to a %s chart, which shows each source's latest value", k, sp.Type)
			case len(types) <= 2:
				b.add(l, "%s applies to a %s chart only", k, strings.Join(types, " or "))
			case !rangeBar || (k != "type" && k != "yaxis_id"): // a rangeBar's own problem below
				b.add(l, "%s does not apply to a %s chart", k, sp.Type)
			}
		}
		if value {
			s.AxisID = ""
		}
		switch {
		case rangeBar && (s.Type != "" || s.Stats != nil || s.Group != nil):
			b.add(e.Line, "a rangeBar chart draws each entity's states: type, statistics and group_by don't apply")
		case rangeBar && s.AxisID != "":
			b.add(e.Line, "a rangeBar chart has no value axis: yaxis_id doesn't apply")
		case need != "" && s.Stats != nil && sp.Type == chart.RangeArea && s.Group == nil:
			// each statistics period's min and max
		case need != "" && (s.Group == nil || s.Group.Func != need):
			alt := ""
			if sp.Type == chart.RangeArea {
				alt = ", or statistics"
			}
			b.add(e.Line, "a %s chart draws several values per bucket: give each source group_by: { func: %s, duration: 1h }%s", sp.Type, need, alt)
		case s.Group != nil && need == "" && contains([]string{"minmax", "ohlc", "box"}, s.Group.Func):
			for t, f := range chart.ArrayFuncs {
				if f == s.Group.Func {
					b.add(e.Line, "group_by func %s is for a %s chart", f, t)
				}
			}
		}
		if s.AxisID != "" && chart.Applies(chart.SourceSettingTypes, "yaxis_id", sp.Type) {
			s.Axis = -1
			for i, a := range sp.Axes {
				if a.ID == s.AxisID {
					s.Axis = i
				}
			}
			if s.Axis < 0 {
				var ids []string
				for _, a := range sp.Axes {
					if a.ID != "" {
						ids = append(ids, a.ID)
					}
				}
				if len(ids) == 0 {
					b.add(e.Line, "yaxis_id %q: the chart has no yaxis with an id to name", s.AxisID)
				} else {
					b.add(e.Line, "yaxis_id %q: use one of the chart's axes: %s%s", s.AxisID, strings.Join(ids, ", "), suggest(s.AxisID, toSet(ids)))
				}
				s.Axis = 0
			}
		}
		if s.Group != nil && sp.Span > 0 && sp.Span/s.Group.Duration > 1000 {
			b.add(e.Line, "group_by duration is too short for the graph_span: at most 1000 buckets")
		}
		if sp.Span > chart.LongHistory && chart.WholeHistory(sp.Type, s) {
			b.warn(e.Line, "%s adds up every reading of %s over %s, which for a busy sensor can be too many to draw: give the source statistics (statistics: { period: hour }), or a shorter graph_span",
				map[bool]string{true: "group_by", false: "a " + sp.Type + " chart"}[s.Group != nil], s.Entity, sy.GraphSpan)
		}
		sp.Series = append(sp.Series, s)
	}
	return sp, b.fields(raw, "", "")
}

// gaugeStyle reads style.gauge for a gauge or a radial bar: the arc and the
// range, and a radial bar's middle and what it shows.
func (b *builder) gaugeStyle(style *styleYAML, sp *chart.Spec) {
	g := style.Gauge
	if g == nil {
		g = &gaugeYAML{line: style.line}
	}
	sp.GaugeStart, sp.GaugeEnd = chart.DefaultRadialStart, chart.DefaultRadialEnd
	if sp.Type == chart.Gauge {
		sp.GaugeStart, sp.GaugeEnd = chart.DefaultGaugeStart, chart.DefaultGaugeEnd
		for _, k := range []string{"hollow", "total", "percent"} {
			if l, ok := g.keys[k]; ok {
				b.add(l, "style.gauge.%s applies to a radialBar chart only", k)
			}
		}
	}
	angle := func(key string, p *float64, into *float64) {
		if p == nil {
			return
		}
		if *p < -360 || *p > 360 {
			b.add(at(g.keys, key, g.line), "style.gauge.%s must be -360–360 (degrees, 0 at the top)", key)
		}
		*into = *p
	}
	angle("start_angle", g.StartAngle, &sp.GaugeStart)
	angle("end_angle", g.EndAngle, &sp.GaugeEnd)
	if d := sp.GaugeEnd - sp.GaugeStart; d <= 0 || d > 360 {
		b.add(at(g.keys, "end_angle", g.line), "the gauge's arc runs clockwise from start_angle to end_angle: end after start, at most 360 degrees on")
	}
	if g.Min != nil && g.Max != nil && *g.Max <= *g.Min {
		b.add(at(g.keys, "max", g.line), "max must be greater than min")
	}
	sp.GaugeMin, sp.GaugeMax = g.Min, g.Max
	sp.GaugeHollow = chart.DefaultGaugeHollow
	if g.Hollow != nil {
		if *g.Hollow < 0 || *g.Hollow > 95 {
			b.add(at(g.keys, "hollow", g.line), "style.gauge.hollow must be 0–95 (percent of the radius)")
		}
		sp.GaugeHollow = *g.Hollow
	}
	if g.Total != nil {
		sp.GaugeTotal = *g.Total
	}
	if g.Percent != nil {
		sp.GaugePercent = *g.Percent
	}
}

// axes builds a chart's value axes: the yaxis list, or one fitted to the
// data. A lone axis needs no id.
func (b *builder) axes(sy sectionYAML) []chart.Axis {
	if len(sy.YAxis) == 0 {
		return []chart.Axis{{}}
	}
	var out []chart.Axis
	seen := map[string]bool{}
	for _, y := range sy.YAxis {
		a := chart.Axis{ID: y.ID, Opposite: y.Opposite, Min: y.Min, Max: y.Max, Decimals: y.Decimals}
		switch {
		case y.ID == "" && len(sy.YAxis) > 1:
			b.add(y.line, "with several axes, each needs an id, the name sources give in yaxis_id")
		case seen[y.ID]:
			b.add(y.line, "axis id %q is used twice", y.ID)
		}
		seen[y.ID] = true
		if y.Show != nil && !*y.Show {
			a.Hidden = true
		}
		if y.Min != nil && y.Max != nil && *y.Max <= *y.Min {
			b.add(at(y.keys, "max", y.line), "max must be greater than min")
		}
		if y.Decimals != nil && (*y.Decimals < 0 || *y.Decimals > 6) {
			b.add(at(y.keys, "decimals", y.line), "decimals must be 0–6")
		}
		out = append(out, a)
	}
	return out
}

// band builds a state band.
func (b *builder) band(y bandYAML) chart.Band {
	bd := chart.Band{Entity: y.Entity, Attribute: y.Attribute, States: y.States, Label: y.Label, Line: y.line}
	if !entityRe.MatchString(y.Entity) {
		b.add(y.line, "a state band needs an entity id like climate.hall (got %q)", y.Entity)
	}
	if y.MinDuration != "" {
		d, err := chart.ParseDuration(y.MinDuration)
		if err != nil {
			b.add(at(y.keys, "min_duration", y.line), "min_duration: %v", err)
		}
		bd.MinDuration = d
	}
	if y.Opacity != nil {
		if *y.Opacity < 0 || *y.Opacity > 1 {
			b.add(at(y.keys, "opacity", y.line), "opacity must be 0–1")
		}
		bd.Opacity = y.Opacity
	}
	if c := y.Color; c.one != "" {
		bd.Color = b.color(c.line, c.one)
	} else if len(c.per.Keys) > 0 {
		bd.Colors = map[string]string{}
		for _, k := range c.per.Keys {
			bd.Colors[k] = b.color(c.per.Lines[k], c.per.Vals[k])
		}
	}
	return bd
}

// elem merges an item's presets under its own settings and builds the spec
// for the section kind.
func (b *builder) elem(kind string, it itemYAML) Elem {
	var etpl *Template
	if b.resolving { // its mirror's id, if templated
		etpl = nil
	} else {
		var ok bool
		it.Entity, etpl, ok = b.entity(it.Entity, it.line)
		if !ok {
			b.add(it.line, "item needs an entity id like sensor.outside_temp (got %q)", it.Entity)
		}
	}
	allowed := toSet(itemFields[kind])
	for k, line := range it.keys {
		if k != "entity" && k != "preset" && !allowed[k] {
			b.add(line, "%q does not apply to a %s item (it uses: %s)", k, kind, strings.Join(itemFields[kind], ", "))
		}
	}
	if !b.resolving {
		b.shortName(it.ShortName, at(it.keys, "short_name", it.line))
	}
	var m itemYAML
	for _, name := range it.Preset {
		p, ok := b.presets[name]
		if !ok {
			if name == "alert_on" {
				b.add(it.line, "preset alert_on is blink_on: the value blinks while it's on, and keeps its colors")
				continue
			}
			b.add(it.line, "unknown preset %q%s", name, suggest(name, keys(b.presets)))
			continue
		}
		m = overlay(m, p)
	}
	m = overlay(m, it)
	// A templated setting counts as written; until its template has a
	// result, the settings' defaults stand in for it.
	has := func(k string) bool { _, ok := m.tpls[k]; return ok }

	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	num := func(p *float64) float64 {
		if p == nil {
			return 0
		}
		return *p
	}
	dec := 0
	if m.FloatPrecision != nil {
		dec = *m.FloatPrecision
		if dec < 0 || dec > 6 {
			b.add(it.line, "float_precision must be 0–6")
		}
	}
	needRange := func() {
		switch {
		case m.Max == nil && has("max"):
			mx := num(m.Min) + 1
			m.Max = &mx
		case m.Max == nil:
			b.add(it.line, "a %s item needs max (directly or from a preset)", kind)
		case num(m.Max) <= num(m.Min):
			b.add(it.line, "max must be greater than min")
		}
	}

	e := Elem{Entity: it.Entity, EntityTpl: etpl, Line: it.line, keys: it.keys}
	if m.Rounded != nil {
		e.Rounded = b.rounded(*m.Rounded, at(it.keys, "rounded", it.line))
	}
	switch kind {
	case KindBars:
		e.Kind = ElemBar
		needRange()
		e.Bar = view.BarSpec{Label: str(m.Name), Short: str(m.ShortName), Max: num(m.Max), Unit: str(m.Unit), Decimals: dec}
		if m.Color != nil {
			e.Bar.Color = b.color(it.line, *m.Color)
		}
	case KindMeters:
		e.Kind = ElemMeter
		needRange()
		seg := 16
		if m.SegmentCount != nil {
			seg = *m.SegmentCount
			if seg < 2 || seg > 64 {
				b.add(it.line, "segment_count must be 2–64")
			}
		}
		e.Meter = view.MeterSpec{Label: str(m.Name), Short: str(m.ShortName), Min: num(m.Min), Max: num(m.Max), Unit: str(m.Unit), Decimals: dec, Segments: seg,
			Colors: b.levels(it.line, m, num(m.Min), num(m.Max))}
	case KindReadouts:
		// A readout shows any state; max (or segments) colors a number.
		e.Kind = ElemReadout
		e.Readout = view.ReadoutSpec{Label: str(m.Name), Short: str(m.ShortName), Min: num(m.Min), Max: num(m.Max), Unit: str(m.Unit), Decimals: dec, States: m.States}
		switch {
		case m.Max != nil || has("max"):
			needRange()
			e.Readout.Min, e.Readout.Max = num(m.Min), num(m.Max)
			e.Readout.Colors = b.levels(it.line, m, num(m.Min), num(m.Max))
		case len(m.Segments) > 0:
			e.Readout.Colors = b.levels(it.line, m, 0, 0)
		case m.Min != nil || has("min"):
			b.add(it.line, "min is the bottom of a number's colors: give max too")
		}
	case KindChart:
		e.Kind = ElemSeries
		e.Series = b.series(it.Entity, it.line, m)
	default: // cells, cascade
		e.Kind = ElemTile
		e.Tile = view.TileSpec{Label: str(m.Name), Short: str(m.ShortName), Unit: str(m.Unit), Format: formatter(m), States: m.States, Animations: b.animations(it.Entity, m)}
		if kind == KindCascade {
			e.Tile.Label, e.Tile.Short = "", ""
		}
	}
	if !b.resolving {
		e.Fields = b.fields(m.tpls, it.Entity, "")
		e.merged, e.section = m, kind
	}
	return e
}

// Resolve is the item with its templates' results (val) in place of the
// settings they are written for. A result val has no value for keeps the
// setting as the site file gives it; results that make the item one the
// site file couldn't load (max not above min) leave the item as it is,
// and say why.
func (e Elem) Resolve(val Value) (Elem, []string) {
	if len(e.Fields) == 0 {
		return e, nil
	}
	m := e.merged
	m.Entity, m.line, m.keys, m.Preset = e.Entity, e.Line, nil, nil
	m.tpls = map[string]rawTemplate{}
	for k, v := range e.merged.tpls {
		m.tpls[k] = v
	}
	m.States = maps.Clone(m.States)
	m.Segments = slices.Clone(m.Segments)
	m.Animations = slices.Clone(m.Animations)
	for _, k := range sortedKeys(e.Fields) {
		v, ok := val(k, e.Fields[k], itemKind(k))
		if !ok {
			continue
		}
		setItem(&m, k, v)
		delete(m.tpls, k)
	}
	b := &builder{errs: &Errors{}, resolving: true}
	out := b.elem(e.section, m)
	if len(b.errs.Problems) > 0 {
		msgs := make([]string, len(b.errs.Problems))
		for i, p := range b.errs.Problems {
			msgs[i] = p.Msg
		}
		return e, msgs
	}
	out.Fields, out.merged, out.section, out.keys = e.Fields, e.merged, e.section, e.keys
	out.EntityTpl = e.EntityTpl
	return out, nil
}

// itemKind is what an item setting's template must give.
func itemKind(key string) Kind {
	switch last := key[strings.LastIndex(key, ".")+1:]; {
	case key == "float_precision", key == "segment_count":
		return KindInt
	case key == "min", key == "max", strings.HasPrefix(key, "segments.") && last == "from":
		return KindNumber
	case key == "color", strings.HasPrefix(key, "segments.") && last == "color":
		return KindColor
	case strings.HasPrefix(key, "animations."):
		return KindBool
	}
	return KindText
}

// setItem sets an item's setting key to a template's result v, checked
// as itemKind's.
func setItem(m *itemYAML, key string, v string) {
	v = strings.TrimSpace(v)
	f, _ := strconv.ParseFloat(v, 64)
	n := int(f)
	parts := strings.Split(key, ".")
	switch parts[0] {
	case "name":
		m.Name = &v
	case "short_name":
		m.ShortName = nil // a template that gives nothing: the name shows
		if v != "" {
			m.ShortName = &v
		}
	case "unit":
		m.Unit = &v
	case "float_precision":
		m.FloatPrecision = &n
	case "segment_count":
		m.SegmentCount = &n
	case "min":
		m.Min = &f
	case "max":
		m.Max = &f
	case "color":
		m.Color = &v
	case "states":
		if m.States == nil {
			m.States = map[string]string{}
		}
		m.States[strings.TrimPrefix(key, "states.")] = v
	case "segments":
		if i, err := strconv.Atoi(parts[1]); err == nil && i < len(m.Segments) {
			if parts[2] == "from" {
				m.Segments[i].From = &f
			} else {
				m.Segments[i].Color = v
			}
		}
	case "animations":
		if i, err := strconv.Atoi(parts[1]); err == nil && i < len(m.Animations) {
			on, _ := Truthy(v)
			m.Animations[i].whileIs = &on
		}
	}
}

// sortedKeys are a map's keys, in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// series builds a chart series from an item's merged settings, with LCARdS's
// defaults.
func (b *builder) series(entity string, line int, m itemYAML) chart.Series {
	s := chart.Series{Entity: entity, Decimals: m.FloatPrecision, States: m.States}
	if m.Name != nil {
		s.Label = *m.Name
	}
	if m.Unit != nil {
		s.Unit = *m.Unit
	}
	if m.Color != nil {
		s.Color = b.color(line, *m.Color)
	}
	oneOf := func(what, v string, allowed []string) {
		if !contains(allowed, v) {
			b.add(line, "%s %q: use one of %s%s", what, v, strings.Join(allowed, ", "), suggest(v, toSet(allowed)))
		}
	}
	if m.Type != nil {
		oneOf("type", *m.Type, chart.SeriesTypes)
		s.Type = *m.Type
	}
	if m.Curve != nil {
		oneOf("curve", *m.Curve, chart.Curves)
		s.Curve = *m.Curve
	}
	inRange := func(what string, p *float64, lo, hi float64) *float64 {
		if *p < lo || *p > hi {
			b.add(line, "%s must be %g–%g", what, lo, hi)
		}
		return p
	}
	if m.StrokeWidth != nil {
		s.StrokeWidth = inRange("stroke_width", m.StrokeWidth, 0, 20)
	}
	if m.StrokeDash != nil {
		s.StrokeDash = inRange("stroke_dash", m.StrokeDash, 0, 20)
	}
	if m.Opacity != nil {
		s.Opacity = inRange("opacity", m.Opacity, 0, 1)
	}
	if st := m.Statistics; st != nil {
		s.Stats = &chart.Stats{Type: "mean", Period: "hour"}
		if st.Type != "" {
			oneOf("statistics type", st.Type, chart.StatTypes)
			s.Stats.Type = st.Type
		}
		if st.Period != "" {
			oneOf("statistics period", st.Period, chart.StatPeriods)
			s.Stats.Period = st.Period
		}
	}
	if g := m.GroupBy; g != nil {
		s.Group = &chart.Group{Func: "avg", Fill: "last"}
		if g.Duration == "" {
			b.add(g.line, "group_by needs a duration, like 1h")
		} else if d, err := chart.ParseDuration(g.Duration); err != nil {
			b.add(g.line, "group_by: %v", err)
		} else {
			s.Group.Duration = d
		}
		if g.Func != "" {
			oneOf("group_by func", g.Func, chart.GroupFuncs)
			s.Group.Func = g.Func
		}
		if g.Fill != "" {
			oneOf("group_by fill", g.Fill, chart.GroupFills)
			s.Group.Fill = g.Fill
		}
		if s.Group.Duration == 0 {
			s.Group = nil
		}
	}
	if s.Stats != nil && s.Group != nil {
		b.add(line, "use statistics or group_by, not both: statistics are already grouped by period")
	}
	if m.MinDuration != nil {
		d, err := chart.ParseDuration(*m.MinDuration)
		if err != nil {
			b.add(line, "min_duration: %v", err)
		}
		s.MinDuration = d
	}
	if m.YAxisID != nil {
		s.AxisID = *m.YAxisID
	}
	s.Path = m.Path
	if m.Feeds != nil {
		s.Feeds = *m.Feeds
	}
	if m.PartOf != nil {
		s.PartOf = *m.PartOf
	}
	if s.Feeds != "" && s.PartOf != "" {
		b.add(line, "a sankey item feeds a box or is part of one, not both")
	}
	return s
}

// formatter builds a tile's text formatter: state words, fixed decimals, both
// (words first), or nil (raw passthrough).
func formatter(m itemYAML) view.Formatter {
	var words, fixed view.Formatter
	if len(m.States) > 0 {
		words = view.Map(m.States)
	}
	if m.FloatPrecision != nil {
		fixed = view.Fixed(*m.FloatPrecision)
	}
	switch {
	case words != nil && fixed != nil:
		return func(raw string) string {
			if _, ok := m.States[strings.TrimSpace(raw)]; ok {
				return words(raw)
			}
			return fixed(raw)
		}
	case words != nil:
		return words
	case fixed != nil:
		return fixed
	}
	return nil
}

// animations are an item's animations, LCARdS's, checked: the ones the
// stylesheet can draw, on the item's own entity.
func (b *builder) animations(entity string, m itemYAML) []view.Animation {
	var out []view.Animation
	for i, a := range m.Animations {
		_, whileTpl := m.tpls[fmt.Sprintf("animations.%d.while", i)]
		if a.Enabled != nil && !*a.Enabled {
			continue
		}
		an := view.Animation{Preset: a.Preset, Essential: a.EssentialMotion}
		switch {
		case a.Preset == "":
			b.add(a.line, "an animation needs a preset: %s", strings.Join(AnimationPresets, ", "))
		case !slices.Contains(AnimationPresets, a.Preset):
			b.add(a.line, "animation preset %q: Duotronic LCARS draws %s; LCARdS's others play in the browser%s", a.Preset, strings.Join(AnimationPresets, ", "), suggest(a.Preset, toSet(AnimationPresets)))
		}
		hasWhile := a.While != nil || whileTpl || a.whileIs != nil
		switch a.Trigger {
		case "", "on_load":
			if hasWhile {
				b.add(a.line, "while needs trigger: on_entity_change, as in LCARdS")
			}
		case "on_entity_change":
			if !hasWhile {
				b.add(a.line, "an item's on_entity_change animation plays while a condition holds: add while (a page redraws a value whenever it changes, so a play on one change can't be told from a redraw)")
			}
		default:
			b.add(a.line, "animation trigger %q: use on_load (it always plays) or on_entity_change with while", a.Trigger)
		}
		if a.Entity != "" && a.Entity != entity {
			b.add(a.line, "an item's animation watches the item's entity (%s), not %s", entity, a.Entity)
		}
		if a.Loop != nil && a.Loop != true {
			b.add(a.line, "loop: %v: an item's animation loops (loop: true) while it plays; a page redraws a value whenever it changes, which would play a set number of loops again", a.Loop)
		}
		switch d := a.Duration.(type) {
		case nil:
		case int:
			if d <= 0 {
				b.add(a.line, "duration must be more than 0 (milliseconds each way)")
			}
			an.Duration = d
		case float64:
			if d <= 0 {
				b.add(a.line, "duration must be more than 0 (milliseconds each way)")
			}
			an.Duration = int(d)
		default:
			b.add(a.line, "duration: a number of milliseconds each way (LCARdS's map_range isn't drawn)")
		}
		switch {
		case a.whileIs != nil:
			on := *a.whileIs
			an.While = func(string) bool { return on }
		case whileTpl:
			an.While = func(string) bool { return false } // until its template gives true
		case a.While != nil:
			an.While = b.while(a.While)
		}
		out = append(out, an)
	}
	return out
}

// while is LCARdS's while condition as a test of a raw state.
func (b *builder) while(w *whileYAML) func(string) bool {
	bounds := w.Above != nil || w.AtLeast != nil || w.Below != nil || w.AtMost != nil
	switch {
	case w.State != nil && (w.NotState != nil || bounds), w.NotState != nil && bounds:
		b.add(w.line, "while: state and not_state are each used alone, as in LCARdS")
	case w.State != nil:
		s := *w.State
		return func(raw string) bool { return strings.TrimSpace(raw) == s }
	case w.NotState != nil:
		s := *w.NotState
		return func(raw string) bool { return strings.TrimSpace(raw) != s }
	case !bounds:
		b.add(w.line, "while needs a condition: state, not_state, above, at_least, below or at_most")
	}
	return func(raw string) bool {
		f, ok := view.Num(raw)
		return ok && (w.Above == nil || f > *w.Above) && (w.AtLeast == nil || f >= *w.AtLeast) &&
			(w.Below == nil || f < *w.Below) && (w.AtMost == nil || f <= *w.AtMost)
	}
}

// levels are a meter's or readout's colors: its segments, or the theme's
// level colors spread evenly.
func (b *builder) levels(line int, m itemYAML, min, max float64) []view.ColorStep {
	if len(m.Segments) > 0 {
		steps := make([]view.ColorStep, 0, len(m.Segments))
		for i, sg := range m.Segments {
			_, fromTpl := m.tpls[fmt.Sprintf("segments.%d.from", i)]
			_, colorTpl := m.tpls[fmt.Sprintf("segments.%d.color", i)]
			var st view.ColorStep
			switch {
			case sg.Color != "":
				st.Color = b.color(sg.line, sg.Color)
			case colorTpl:
				st.Color = LevelStops[0] // until its template gives one
			default:
				b.add(sg.line, "a segment needs a color")
			}
			switch {
			case sg.From != nil:
				st.From = *sg.From
			case fromTpl:
				st.From = min // until its template gives one
			default:
				b.add(sg.line, "a segment needs from: the value its color starts at")
			}
			steps = append(steps, st)
		}
		sort.SliceStable(steps, func(i, j int) bool { return steps[i].From < steps[j].From })
		return steps
	}
	return view.EvenColors(LevelStops, min, max)
}

// overlay returns base with every setting top sets replacing it.
func overlay(base, top itemYAML) itemYAML {
	// A setting top writes, as a value or a template, replaces base's
	// template for it, and all of its templates inside it (states.on).
	if len(base.tpls) > 0 || len(top.tpls) > 0 {
		tpls := map[string]rawTemplate{}
		for k, v := range base.tpls {
			field, _, _ := strings.Cut(k, ".")
			if _, set := top.keys[field]; !set {
				tpls[k] = v
			}
		}
		for k, v := range top.tpls {
			tpls[k] = v
		}
		base.tpls = tpls
	}
	if top.Name != nil {
		base.Name = top.Name
	}
	if top.ShortName != nil {
		base.ShortName = top.ShortName
	}
	if top.Unit != nil {
		base.Unit = top.Unit
	}
	if top.FloatPrecision != nil {
		base.FloatPrecision = top.FloatPrecision
	}
	if top.Min != nil {
		base.Min = top.Min
	}
	if top.Max != nil {
		base.Max = top.Max
	}
	if top.SegmentCount != nil {
		base.SegmentCount = top.SegmentCount
	}
	if top.Segments != nil {
		base.Segments = top.Segments
	}
	if top.Color != nil {
		base.Color = top.Color
	}
	if top.States != nil {
		base.States = top.States
	}
	if top.Animations != nil {
		base.Animations = top.Animations
	}
	if top.Rounded != nil {
		base.Rounded = top.Rounded
	}
	if top.Type != nil {
		base.Type = top.Type
	}
	if top.Curve != nil {
		base.Curve = top.Curve
	}
	if top.StrokeWidth != nil {
		base.StrokeWidth = top.StrokeWidth
	}
	if top.StrokeDash != nil {
		base.StrokeDash = top.StrokeDash
	}
	if top.Opacity != nil {
		base.Opacity = top.Opacity
	}
	if top.Statistics != nil {
		base.Statistics = top.Statistics
	}
	if top.GroupBy != nil {
		base.GroupBy = top.GroupBy
	}
	if top.MinDuration != nil {
		base.MinDuration = top.MinDuration
	}
	if top.YAxisID != nil {
		base.YAxisID = top.YAxisID
	}
	if top.Path != nil {
		base.Path = top.Path
	}
	if top.Feeds != nil {
		base.Feeds = top.Feeds
	}
	if top.PartOf != nil {
		base.PartOf = top.PartOf
	}
	return base
}

// color reads a color as the site file writes it (resolveColor).
func (b *builder) color(line int, c string) string {
	css, err := resolveColor(c)
	if err != nil {
		b.add(line, "%v", err)
	}
	return css
}

// at returns the line of a setting, or def if it wasn't written.
func at(keys map[string]int, key string, def int) int {
	if l, ok := keys[key]; ok {
		return l
	}
	return def
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func toSet(list []string) map[string]bool {
	m := make(map[string]bool, len(list))
	for _, v := range list {
		m[v] = true
	}
	return m
}

func keys[T any](m map[string]T) map[string]bool {
	out := make(map[string]bool, len(m))
	for k := range m {
		out[k] = true
	}
	return out
}
