package site

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/view"
)

// MaxPages is how many pages fit the frame's numbered sidebar blocks (03–09).
const MaxPages = 7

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

// Parse checks site YAML; name is used in error messages.
func Parse(name string, data []byte) (*Site, error) {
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
	var f fileYAML
	if err := root.Decode(&f); err != nil {
		errs.Problems = append(errs.Problems, yamlProblems(err)...)
		return nil, errs
	}
	s := build(&f, errs)
	if len(errs.Problems) > 0 {
		sort.SliceStable(errs.Problems, func(i, j int) bool { return errs.Problems[i].Line < errs.Problems[j].Line })
		return nil, errs
	}
	return s, nil
}

const defaultLabel = "LCARS"

// ── file schema ─────────────────────────────────────────────

type fileYAML struct {
	Site     string               `yaml:"site"`
	Presets  orderedMap[itemYAML] `yaml:"presets"`
	Controls orderedMap[ctlYAML]  `yaml:"controls"`
	Panels   []panelYAML          `yaml:"panels"`
	Pages    []pageYAML           `yaml:"pages"`
	line     int
	keys     map[string]int // setting → its line
}

type pageYAML struct {
	Slug     string          `yaml:"slug"`
	Title    string          `yaml:"title"`
	Banner   string          `yaml:"banner"`
	Screen   string          `yaml:"screen"`
	Controls []string        `yaml:"controls"`
	Columns  [][]sectionYAML `yaml:"columns"`
	line     int
	keys     map[string]int // setting → its line
}

type sectionYAML struct {
	Heading    string       `yaml:"heading"`
	Kind       string       `yaml:"kind"`
	PillCols   int          `yaml:"pill_cols"`
	Color      string       `yaml:"color"`
	Items      []itemYAML   `yaml:"items"`
	Groups     [][]string   `yaml:"groups"`
	ChartType  string       `yaml:"chart_type"`
	GraphSpan  string       `yaml:"graph_span"`
	Height     *lengthYAML  `yaml:"height"`
	YAxis      []axisYAML   `yaml:"yaxis"`
	StateBands []bandYAML   `yaml:"state_bands"`
	Style      *styleYAML   `yaml:"style"`
	Sources    []sourceYAML `yaml:"sources"`
	Slider     *sliderYAML  `yaml:"-"` // a slider section, decoded on its own
	line       int
	keys       map[string]int
}

// sliderYAML is a slider section: LCARdS's slider card config, the part a
// slider drawn on the server can honour, with the section's heading and
// height.
type sliderYAML struct {
	Heading         string         `yaml:"heading"`
	Kind            string         `yaml:"kind"`
	Height          *lengthYAML    `yaml:"height"`
	Entity          string         `yaml:"entity"`
	Preset          string         `yaml:"preset"`
	Component       string         `yaml:"component"`
	Control         *controlYAML   `yaml:"control"`
	Style           map[string]any `yaml:"style"`
	Text            map[string]any `yaml:"text"`
	RangesAttribute string         `yaml:"ranges_attribute"`
	StateAttribute  string         `yaml:"state_attribute"`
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
}

// sliderKeys are LCARdS slider card settings a slider drawn on the server
// can't honour, and the site file's own that a slider doesn't take.
var sliderKeys = map[string]string{
	"type":       "a slider section is LCARdS's slider card: leave out type",
	"items":      "a slider names one entity, as LCARdS's slider card does: entity: light.bridge",
	"width":      "a slider fills its column's width; set its height",
	"min_width":  "a slider fills its column's width; set its height",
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
	keys, err := strictDecode(n, (*plain)(c), "a slider's control")
	if err != nil {
		return err
	}
	c.line, c.keys = n.Line, keys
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
}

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

// sourceNames are the item settings a source writes in LCARdS's words.
var sourceNames = map[string]string{"label": "name", "decimals": "float_precision"}

// item is the source as an item.
func (sy sourceYAML) item() itemYAML {
	keys := map[string]int{}
	for k, l := range sy.keys {
		for item, src := range sourceNames {
			if k == src {
				k = item
			}
		}
		keys[k] = l
	}
	return itemYAML{Entity: sy.Entity, Preset: sy.Preset, Label: sy.Name, Unit: sy.Unit, Decimals: sy.FloatPrecision,
		Color: sy.Color, States: sy.States.words, Type: sy.Type, Curve: sy.Curve, StrokeWidth: sy.StrokeWidth, StrokeDash: sy.StrokeDash,
		Opacity: sy.Opacity, Statistics: sy.Statistics, GroupBy: sy.GroupBy, MinDuration: sy.MinDuration, YAxisID: sy.YAxisID,
		Path: sy.Path, Feeds: sy.Feeds, PartOf: sy.PartOf, line: sy.line, keys: keys}
}

// lengthYAML is a size: a number of pixels, as LCARdS reads one, or a CSS
// length written out.
type lengthYAML struct {
	css  string
	ok   bool
	line int
}

var lengthRe = regexp.MustCompile(`^(\d+(?:\.\d+)?)(px|rem|em|vh)$`)

func (l *lengthYAML) UnmarshalYAML(n *yaml.Node) error {
	l.line = n.Line
	if n.Kind != yaml.ScalarNode {
		return nil
	}
	v := strings.TrimSpace(n.Value)
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		l.css, l.ok = strconv.FormatFloat(f, 'f', -1, 64)+"px", f > 0
		return nil
	}
	if m := lengthRe.FindStringSubmatch(v); m != nil {
		f, _ := strconv.ParseFloat(m[1], 64)
		l.css, l.ok = v, f > 0
	}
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

// bandColor is one colour, or a colour per state or class of states.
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
		return lineErr{n.Line, "a band's color is one colour, or a mapping of states to colours"}
	}
	return n.Decode(&c.per)
}

type thresholdYAML struct {
	Value *float64 `yaml:"value"`
	Label string   `yaml:"label"`
	Color string   `yaml:"color"`
	Dash  bool     `yaml:"dash"`
	line  int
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
	Entity      string            `yaml:"entity"`
	Preset      stringList        `yaml:"preset"`
	Label       *string           `yaml:"label"`
	Unit        *string           `yaml:"unit"`
	Decimals    *int              `yaml:"decimals"`
	Min         *float64          `yaml:"min"`
	Max         *float64          `yaml:"max"`
	Segments    *int              `yaml:"segments"`
	Color       *string           `yaml:"color"`
	Stops       []string          `yaml:"stops"`
	States      map[string]string `yaml:"states"`
	AlertStates []string          `yaml:"alert_states"`
	AlertAt     *float64          `yaml:"alert_at"`
	AlertBelow  *float64          `yaml:"alert_below"`
	Type        *string           `yaml:"-"`
	Curve       *string           `yaml:"-"`
	StrokeWidth *float64          `yaml:"-"`
	StrokeDash  *float64          `yaml:"-"`
	Opacity     *float64          `yaml:"-"`
	Statistics  *statsYAML        `yaml:"-"`
	GroupBy     *groupYAML        `yaml:"-"`
	MinDuration *string           `yaml:"-"`
	YAxisID     *string           `yaml:"-"`
	Path        stringList        `yaml:"-"`
	Feeds       *string           `yaml:"-"`
	PartOf      *string           `yaml:"-"`
	line        int
	keys        map[string]int // settings written in this mapping → line
}

type ctlYAML struct {
	Label          string   `yaml:"label"`
	Entity         string   `yaml:"entity"`
	Domain         string   `yaml:"domain"`
	On             string   `yaml:"on"`
	Off            string   `yaml:"off"`
	ActiveStates   []string `yaml:"active_states"`
	InactiveStates []string `yaml:"inactive_states"`
	line           int
}

func (f *fileYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain fileYAML
	keys, err := strictDecode(n, (*plain)(f), "the site file")
	if err != nil {
		return err
	}
	f.line, f.keys = n.Line, keys
	return nil
}

func (p *pageYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain pageYAML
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
	if scalarAt(n, "kind") == KindSlider {
		sl := &sliderYAML{}
		if err := n.Decode(sl); err != nil {
			return err
		}
		*s = sectionYAML{Heading: sl.Heading, Kind: KindSlider, Slider: sl, line: sl.line, keys: sl.keys}
		return nil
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
	keys, err := strictDecode(n, (*plain)(it), "an item")
	if err != nil {
		return err
	}
	it.line, it.keys = n.Line, keys
	return nil
}

func (t *thresholdYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain thresholdYAML
	if _, err := strictDecode(n, (*plain)(t), "a threshold"); err != nil {
		return err
	}
	t.line = n.Line
	return nil
}

func (a *axisYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain axisYAML
	keys, err := strictDecode(n, (*plain)(a), "an axis")
	if err != nil {
		return err
	}
	a.line, a.keys = n.Line, keys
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
	keys, err := strictDecode(n, (*plain)(sy), "a source")
	if err != nil {
		return err
	}
	sy.line, sy.keys = n.Line, keys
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

func (c *ctlYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain ctlYAML
	if _, err := strictDecode(n, (*plain)(c), "a control"); err != nil {
		return err
	}
	c.line = n.Line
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
			var n int
			fmt.Sscan(m[1], &n)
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
var builtinPresets = func() orderedMap[itemYAML] {
	var m orderedMap[itemYAML]
	if err := yaml.Unmarshal(builtinPresetsYAML, &m); err != nil {
		panic("site: built-in presets: " + err.Error())
	}
	return m
}()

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

// buttonYAML is one button of a sidebar panel.
type buttonYAML struct {
	Label   *string `yaml:"label"`
	Control string  `yaml:"control"`
	Page    string  `yaml:"page"`
	Color   string  `yaml:"color"`
	line    int
	keys    map[string]int
}

func (bt *buttonYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain buttonYAML
	keys, err := strictDecode(n, (*plain)(bt), "a button")
	if err != nil {
		return err
	}
	bt.line, bt.keys = n.Line, keys
	return nil
}

type builder struct {
	errs    *Errors
	presets map[string]itemYAML
}

func (b *builder) add(line int, format string, a ...any) {
	b.errs.Problems = append(b.errs.Problems, Problem{line, fmt.Sprintf(format, a...)})
}

func build(f *fileYAML, errs *Errors) *Site {
	b := &builder{errs: errs, presets: map[string]itemYAML{}}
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
		b.presets[k] = p
	}

	s := &Site{Label: f.Site}
	if s.Label == "" {
		s.Label = defaultLabel
	}

	ctlIDs := map[string]bool{}
	for _, id := range f.Controls.Keys {
		c := f.Controls.Vals[id]
		ctl := b.control(id, f.Controls.Lines[id], c)
		ctlIDs[id] = true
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

	if len(f.Pages) > MaxPages {
		b.add(f.Pages[MaxPages].line, "too many pages: the sidebar has blocks for %d", MaxPages)
	}
	slugs := map[string]int{}
	for _, py := range f.Pages {
		p := Page{Slug: py.Slug, Title: py.Title, Banner: py.Banner, Screen: DefaultScreen, Controls: py.Controls, Panels: panels}
		if py.Screen != "" {
			if sc, ok := parseScreen(py.Screen); ok {
				p.Screen = sc
			} else {
				b.add(at(py.keys, "screen", py.line), "page %q: screen %q: give the width and height in pixels, like 1280x800, from %v to %v",
					py.Slug, py.Screen, MinScreen, MaxScreen)
			}
		}
		switch {
		case py.Slug == "":
			b.add(py.line, "page needs a slug (its URL path, e.g. ops)")
		case !slugRe.MatchString(py.Slug):
			b.add(py.line, "page slug %q: use lower-case letters, digits and -", py.Slug)
		case reserved[py.Slug]:
			b.add(py.line, "page slug %q is reserved for the server; choose another", py.Slug)
		case slugs[py.Slug] > 0:
			b.add(py.line, "page slug %q is used twice (first at line %d)", py.Slug, slugs[py.Slug])
		}
		slugs[py.Slug] = py.line
		if py.Title == "" {
			b.add(py.line, "page %q needs a title", py.Slug)
		}
		if p.Banner == "" {
			p.Banner = strings.ToUpper(py.Title)
			if f.Site != "" {
				p.Banner = strings.ToUpper(f.Site) + " • " + p.Banner
			}
		}
		for _, id := range py.Controls {
			if !ctlIDs[id] {
				b.add(at(py.keys, "controls", py.line), "page %q: control %q is not defined under controls%s", py.Slug, id, suggest(id, ctlIDs))
			}
		}
		if len(py.Columns) == 0 {
			b.add(py.line, "page %q has no columns", py.Slug)
		}
		for _, col := range py.Columns {
			var cs []Section
			for _, sy := range col {
				cs = append(cs, b.section(sy, ctlIDs))
			}
			p.Cols = append(p.Cols, cs)
		}
		s.Pages = append(s.Pages, p)
	}
	pageSlugs := map[string]bool{}
	for slug := range slugs {
		pageSlugs[slug] = true
	}
	for _, pn := range panels {
		for _, bt := range pn.Buttons {
			if bt.Page != "" && !pageSlugs[bt.Page] {
				b.add(bt.Line, "button: page %q is not one of the pages%s", bt.Page, suggest(bt.Page, pageSlugs))
			}
		}
	}
	return s
}

// button builds one sidebar button; page links are checked once the pages
// are known.
func (b *builder) button(by buttonYAML, ctlIDs map[string]bool) Button {
	bt := Button{Line: by.line, Control: by.Control, Page: by.Page}
	if by.Label != nil {
		bt.Label = *by.Label
	}
	if by.Control != "" && by.Page != "" {
		b.add(by.line, "a button is a control or a page link, not both")
	}
	if line, ok := by.keys["label"]; ok && by.Control != "" {
		b.add(line, "a control button shows its control's label; set it under controls")
	}
	if by.Control != "" && !ctlIDs[by.Control] {
		b.add(at(by.keys, "control", by.line), "control %q is not defined under controls%s", by.Control, suggest(by.Control, ctlIDs))
	}
	if line, ok := by.keys["color"]; ok {
		if by.Control != "" {
			b.add(line, "a control button shows its state's colour; color applies to a page link or a label")
		} else {
			bt.Color = b.color(line, by.Color)
		}
	}
	return bt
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
	ctl := Control{Line: line, ID: id, Label: c.Label, Entity: c.Entity, Domain: c.Domain, SvcOn: c.On, SvcOff: c.Off}
	if !idRe.MatchString(id) {
		b.add(line, "control id %q: use lower-case letters, digits and _", id)
	}
	if c.Label == "" {
		b.add(c.line, "control %q needs a label", id)
	}
	if !entityRe.MatchString(c.Entity) {
		b.add(c.line, "control %q needs an entity id like light.porch (got %q)", id, c.Entity)
	} else if ctl.Domain == "" {
		ctl.Domain = c.Entity[:strings.IndexByte(c.Entity, '.')]
	}
	switch {
	case len(c.ActiveStates) > 0 && len(c.InactiveStates) > 0:
		b.add(c.line, "control %q: set active_states or inactive_states, not both", id)
	case len(c.ActiveStates) > 0:
		set := toSet(c.ActiveStates)
		ctl.ActiveWhen = func(s string) bool { return set[s] }
	case len(c.InactiveStates) > 0:
		set := toSet(c.InactiveStates)
		ctl.ActiveWhen = func(s string) bool { return !set[s] }
	}
	return ctl
}

// SectionKinds are the section kinds, in documentation order.
var SectionKinds = []string{KindCells, KindBars, KindMeters, KindReadouts, KindCascade, KindControls, KindChart, KindSlider}

// sectionFields are the settings each section kind takes (besides kind).
var sectionFields = map[string][]string{
	KindCells:    {"heading", "items", "pill_cols"},
	KindBars:     {"heading", "items"},
	KindMeters:   {"heading", "items"},
	KindReadouts: {"heading", "items", "color"},
	KindCascade:  {"heading", "items"},
	KindControls: {"heading", "groups", "pill_cols", "color"},
	KindChart:    {"heading", "chart_type", "graph_span", "height", "yaxis", "state_bands", "style", "sources"},
	KindSlider:   {"heading", "height", "entity", "preset", "component", "control", "style", "text", "ranges_attribute", "state_attribute"},
}

// itemFields are the item settings each section kind uses: for a chart, its
// sources' (sourceYAML), by their item names.
var itemFields = map[string][]string{
	KindCells:    {"label", "unit", "decimals", "states", "alert_states", "alert_at", "alert_below"},
	KindCascade:  {"unit", "decimals", "states", "alert_states", "alert_at", "alert_below"},
	KindBars:     {"label", "max", "unit", "decimals", "color"},
	KindMeters:   {"label", "min", "max", "unit", "decimals", "segments", "stops"},
	KindReadouts: {"label", "min", "max", "unit", "decimals", "stops"},
	KindChart: {"label", "unit", "decimals", "color", "type", "curve", "stroke_width", "stroke_dash", "opacity",
		"statistics", "group_by", "states", "min_duration", "yaxis_id", "path", "feeds", "part_of"},
}

func (b *builder) section(sy sectionYAML, ctlIDs map[string]bool) Section {
	sec := Section{Heading: sy.Heading, Kind: sy.Kind, PillCols: sy.PillCols}
	allowed, ok := sectionFields[sy.Kind]
	if !ok {
		b.add(at(sy.keys, "kind", sy.line), "section kind %q: use one of %s%s", sy.Kind, strings.Join(SectionKinds, ", "), suggest(sy.Kind, toSet(SectionKinds)))
		return sec
	}
	if sy.Slider != nil {
		sec.Slider = b.slider(sy.Slider)
		return sec
	}
	for k, line := range sy.keys {
		if k == "items" && sy.Kind == KindChart {
			b.add(line, "a chart lists sources, as LCARdS's chart card does: write sources, with name for label and float_precision for decimals")
		} else if k != "kind" && !contains(allowed, k) {
			b.add(line, "%q does not apply to a %s section (it uses: %s)", k, sy.Kind, strings.Join(allowed, ", "))
		}
	}
	if line, ok := sy.keys["pill_cols"]; ok && sy.PillCols != 1 && sy.PillCols != 3 {
		b.add(line, "pill_cols must be 1 or 3 (leave it out for the default)")
	}
	if line, ok := sy.keys["color"]; ok {
		sec.Color = b.color(line, sy.Color)
	}

	if sy.Kind == KindControls {
		if len(sy.Groups) == 0 {
			b.add(sy.line, "a controls section needs groups: a list of lists of control ids")
		}
		for _, g := range sy.Groups {
			if len(g) == 0 {
				b.add(sy.line, "controls section %q has an empty group", sy.Heading)
			}
			for _, id := range g {
				if !ctlIDs[id] {
					b.add(at(sy.keys, "groups", sy.line), "control %q is not defined under controls%s", id, suggest(id, ctlIDs))
				}
			}
		}
		sec.Groups = sy.Groups
		return sec
	}
	if sy.Kind == KindChart {
		if len(sy.Sources) == 0 {
			b.add(sy.line, "chart section %q has no sources", sy.Heading)
		}
		for _, src := range sy.Sources {
			if p := src.FloatPrecision; p != nil && (*p < 0 || *p > 6) {
				b.add(at(src.keys, "float_precision", src.line), "float_precision must be 0–6")
				src.FloatPrecision = nil
			}
			e := b.elem(sy.Kind, src.item())
			e.Series.Draw = src.States.draw
			sec.Elems = append(sec.Elems, e)
		}
		sec.Chart = b.chart(sy, sec.Elems)
		return sec
	}
	if len(sy.Items) == 0 {
		b.add(sy.line, "%s section %q has no items", sy.Kind, sy.Heading)
	}
	for _, it := range sy.Items {
		sec.Elems = append(sec.Elems, b.elem(sy.Kind, it))
	}
	return sec
}

// slider builds a slider section: LCARdS's card config, checked as far as
// the site file goes (LCARdS checks the rest as it draws).
func (b *builder) slider(sy *sliderYAML) *Slider {
	sl := &Slider{Entity: sy.Entity, Line: sy.line, Config: map[string]any{"entity": sy.Entity}}
	if _, ok := sy.keys["entity"]; !ok {
		b.add(sy.line, "a slider section needs an entity, like light.bridge")
	} else if !entityRe.MatchString(sy.Entity) {
		b.add(sy.keys["entity"], "a slider needs an entity id like light.bridge (got %q)", sy.Entity)
	}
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
	if h := sy.Height; h != nil {
		if !h.ok {
			b.add(h.line, "height: write a number of pixels, or a length in px, rem, em or vh, like 60 or 4rem")
		}
		sl.Height = h.css
	} else {
		sl.Height = sliderHeight(sy.Preset, sy.Component)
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
	}
	for k, v := range map[string]map[string]any{"style": sy.Style, "text": sy.Text} {
		if _, ok := sy.keys[k]; ok {
			sl.Config[k] = jsonable(v)
		}
	}
	for k, v := range map[string]string{"ranges_attribute": sy.RangesAttribute, "state_attribute": sy.StateAttribute} {
		if _, ok := sy.keys[k]; ok {
			sl.Config[k] = v
		}
	}
	return sl
}

// sliderHeight is a slider's height when the site file doesn't give one:
// a bar's, a ring's, or an upright slider's.
func sliderHeight(preset, component string) string {
	switch {
	case strings.HasSuffix(preset, "ring") || component == "ring":
		return "14rem"
	case strings.Contains(preset, "vertical") || preset == "picard-gauge-column":
		return "18rem"
	}
	return "5rem"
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
func (b *builder) chart(sy sectionYAML, elems []Elem) *chart.Spec {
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
	if h := sy.Height; h != nil {
		if !h.ok {
			b.add(h.line, "height: write a number of pixels, or a length in px, rem, em or vh, like 200 or 12rem")
		}
		sp.Height = h.css
	}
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
	if chart.Applies(chart.SettingTypes, "thresholds", sp.Type) {
		sp.ZeroLine = style.ZeroLine
		for _, t := range style.Thresholds {
			th := chart.Threshold{Label: t.Label, Dash: t.Dash}
			if t.Value == nil {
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
		sp.Series = append(sp.Series, s)
	}
	return sp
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
	if !entityRe.MatchString(it.Entity) {
		b.add(it.line, "item needs an entity id like sensor.outside_temp (got %q)", it.Entity)
	}
	allowed := toSet(itemFields[kind])
	for k, line := range it.keys {
		if k != "entity" && k != "preset" && !allowed[k] {
			b.add(line, "%q does not apply to a %s item (it uses: %s)", k, kind, strings.Join(itemFields[kind], ", "))
		}
	}
	var m itemYAML
	for _, name := range it.Preset {
		p, ok := b.presets[name]
		if !ok {
			b.add(it.line, "unknown preset %q%s", name, suggest(name, keys(b.presets)))
			continue
		}
		m = overlay(m, p)
	}
	m = overlay(m, it)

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
	if m.Decimals != nil {
		dec = *m.Decimals
		if dec < 0 || dec > 6 {
			b.add(it.line, "decimals must be 0–6")
		}
	}
	stops := LevelStops
	if len(m.Stops) > 0 && allowed["stops"] {
		stops = nil
		for _, c := range m.Stops {
			stops = append(stops, b.color(it.line, c))
		}
	}
	needRange := func() {
		if m.Max == nil {
			b.add(it.line, "a %s item needs max (directly or from a preset)", kind)
		} else if num(m.Max) <= num(m.Min) {
			b.add(it.line, "max must be greater than min")
		}
	}

	e := Elem{Entity: it.Entity, Line: it.line, keys: it.keys}
	switch kind {
	case KindBars:
		e.Kind = ElemBar
		needRange()
		e.Bar = view.BarSpec{Label: str(m.Label), Max: num(m.Max), Unit: str(m.Unit), Decimals: dec}
		if m.Color != nil {
			e.Bar.Color = b.color(it.line, *m.Color)
		}
	case KindMeters:
		e.Kind = ElemMeter
		needRange()
		seg := 16
		if m.Segments != nil {
			seg = *m.Segments
			if seg < 2 || seg > 64 {
				b.add(it.line, "segments must be 2–64")
			}
		}
		e.Meter = view.MeterSpec{Label: str(m.Label), Min: num(m.Min), Max: num(m.Max), Unit: str(m.Unit), Decimals: dec, Segments: seg, Stops: stops}
	case KindReadouts:
		e.Kind = ElemReadout
		needRange()
		e.Readout = view.ReadoutSpec{Label: str(m.Label), Min: num(m.Min), Max: num(m.Max), Unit: str(m.Unit), Decimals: dec, Stops: stops}
	case KindChart:
		e.Kind = ElemSeries
		e.Series = b.series(it.Entity, it.line, m)
	default: // cells, cascade
		e.Kind = ElemTile
		e.Tile = view.TileSpec{Label: str(m.Label), Unit: str(m.Unit), Format: formatter(m), Class: classifier(m)}
		if kind == KindCascade {
			e.Tile.Label = ""
		}
	}
	return e
}

// series builds a chart series from an item's merged settings, with LCARdS's
// defaults.
func (b *builder) series(entity string, line int, m itemYAML) chart.Series {
	s := chart.Series{Entity: entity, Decimals: m.Decimals, States: m.States}
	if m.Label != nil {
		s.Label = *m.Label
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
	if m.Decimals != nil {
		fixed = view.Fixed(*m.Decimals)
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

// classifier builds a tile's alert classifier from alert_states / alert_at /
// alert_below (the first that fires wins), or nil.
func classifier(m itemYAML) view.Classifier {
	var cs []view.Classifier
	if len(m.AlertStates) > 0 {
		subs := map[string]string{}
		for _, s := range m.AlertStates {
			subs[s] = view.AlertClass
		}
		cs = append(cs, view.Map2(subs))
	}
	if m.AlertAt != nil {
		cs = append(cs, view.Hot(*m.AlertAt))
	}
	if m.AlertBelow != nil {
		cs = append(cs, view.Low(*m.AlertBelow))
	}
	switch len(cs) {
	case 0:
		return nil
	case 1:
		return cs[0]
	}
	return func(raw string) string {
		for _, c := range cs {
			if v := c(raw); v != "" {
				return v
			}
		}
		return ""
	}
}

// overlay returns base with every setting top sets replacing it.
func overlay(base, top itemYAML) itemYAML {
	if top.Label != nil {
		base.Label = top.Label
	}
	if top.Unit != nil {
		base.Unit = top.Unit
	}
	if top.Decimals != nil {
		base.Decimals = top.Decimals
	}
	if top.Min != nil {
		base.Min = top.Min
	}
	if top.Max != nil {
		base.Max = top.Max
	}
	if top.Segments != nil {
		base.Segments = top.Segments
	}
	if top.Color != nil {
		base.Color = top.Color
	}
	if top.Stops != nil {
		base.Stops = top.Stops
	}
	if top.States != nil {
		base.States = top.States
	}
	if top.AlertStates != nil {
		base.AlertStates = top.AlertStates
	}
	if top.AlertAt != nil {
		base.AlertAt = top.AlertAt
	}
	if top.AlertBelow != nil {
		base.AlertBelow = top.AlertBelow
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

// color accepts a palette name (→ var(--name)), var(--name) or #hex.
func (b *builder) color(line int, c string) string {
	switch {
	case contains(Palette, c):
		return "var(--" + c + ")"
	case cssVarRe.MatchString(c), hexRe.MatchString(c):
		return c
	}
	b.add(line, "colour %q: use a palette name (e.g. gold), var(--name) or #hex", c)
	return ""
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
