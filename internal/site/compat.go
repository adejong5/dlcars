package site

// What the site file takes from Home Assistant, HA-LCARS and LCARdS
// (decisions/0019): older setting names refused with their current ones,
// their layout keys set aside, LCARdS's state keys and active states, Home
// Assistant's toggle, and the colors the three name.

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/adejong5/dlcars/internal/view"
)

// ── older settings ──────────────────────────────────────────

// renamed are settings whose names follow Home Assistant's and LCARdS's,
// by where they are: the older name, the current one, and whose it is.
var (
	itemRenames = []rename{
		{"label", "name", "Home Assistant and LCARdS"},
		{"decimals", "float_precision", "LCARdS"},
	}
	controlRenames = []rename{{"label", "name", "Home Assistant and LCARdS"}}
	buttonRenames  = controlRenames
	sectionRenames = []rename{{"kind", "type", "Home Assistant and LCARdS"}}
)

type rename struct{ old, new, whose string }

// layoutKeys are Home Assistant's settings for where a card sits in its
// dashboard. A section copied from a card may carry them; they are set
// aside with a warning.
var layoutKeys = []string{"grid_options", "layout_options", "view_layout", "visibility", "uix", "card_mod"}

// migration readies a site file's YAML before it is decoded: it refuses
// older setting names, saying what they are called, sets aside Home
// Assistant's layout keys with a warning, and takes an LCARdS card's type
// as a section's.
type migration struct{ warns, errs []Problem }

func (m *migration) warn(line int, format string, a ...any) {
	m.warns = append(m.warns, Problem{line, fmt.Sprintf(format, a...)})
}

func (m *migration) fail(line int, format string, a ...any) {
	m.errs = append(m.errs, Problem{line, fmt.Sprintf(format, a...)})
}

// migrate walks a decoded site file.
func migrate(doc *yaml.Node) (warns, errs []Problem) {
	m := &migration{}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil
	}
	root := doc.Content[0]
	if n := valueAt(root, "presets"); n != nil {
		eachValue(n, m.item)
	}
	if n := valueAt(root, "controls"); n != nil {
		eachValue(n, m.control)
	}
	if n := valueAt(root, "panels"); n != nil && n.Kind == yaml.SequenceNode {
		for _, p := range n.Content {
			switch p.Kind {
			case yaml.SequenceNode:
				each(p, m.section)
			case yaml.MappingNode:
				if b := valueAt(p, "buttons"); b != nil {
					each(b, m.button)
				}
			}
		}
	}
	if n := valueAt(root, "pages"); n != nil {
		each(n, func(page *yaml.Node) {
			if cols := valueAt(page, "columns"); cols != nil {
				each(cols, func(col *yaml.Node) { each(col, m.section) })
			}
		})
	}
	return m.warns, m.errs
}

func (m *migration) section(n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		return
	}
	m.renames(n, sectionRenames)
	if t := valueAt(n, "type"); t != nil && t.Kind == yaml.ScalarNode {
		if k, ok := lcardsTypes[t.Value]; ok {
			t.Value = k
		}
	}
	for _, k := range layoutKeys {
		if i := keyIndex(n, k); i >= 0 {
			m.warn(n.Content[i].Line, "%s is Home Assistant's, for where a card sits in its dashboard: Duotronic LCARS ignores it (a section's place is its column)", k)
			n.Content = append(n.Content[:i], n.Content[i+2:]...)
		}
	}
	if items := valueAt(n, "items"); items != nil {
		each(items, m.item)
	}
}

// lcardsTypes are the LCARdS cards a section is: a card's type, copied
// with it, names the section's.
var lcardsTypes = map[string]string{"custom:lcards-chart": KindChart, "custom:lcards-slider": KindSlider}

func (m *migration) item(n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		return
	}
	m.renames(n, itemRenames)
	if i := keyIndex(n, "segments"); i >= 0 && n.Content[i+1].Kind == yaml.ScalarNode {
		m.fail(n.Content[i].Line, "a meter's number of segments is segment_count: segments is the colors, [{ from, color }], as in Home Assistant's gauge card")
	}
	if i := keyIndex(n, "stops"); i >= 0 {
		m.fail(n.Content[i].Line, "stops is segments: [{ from, color }], each color from a value up, as in Home Assistant's gauge card")
	}
	for _, old := range []string{"alert", "alert_states", "alert_at", "alert_below"} {
		if i := keyIndex(n, old); i >= 0 {
			m.fail(n.Content[i].Line, "%s is animations, LCARdS's, which leave the colors alone: %s", old, animationHint(old, n.Content[i+1]))
		}
	}
}

// animationHint is an older alert setting as animations: one blinking
// while each of its states or bounds holds.
func animationHint(name string, v *yaml.Node) string {
	var keys []string
	switch {
	case name == "alert_at":
		keys = []string{"at_least:" + v.Value}
	case name == "alert_below":
		keys = []string{"below:" + v.Value}
	case v.Kind == yaml.SequenceNode:
		for _, s := range v.Content {
			keys = append(keys, s.Value)
		}
	default:
		keys = []string{v.Value}
	}
	var entries []string
	for _, k := range keys {
		w := whileHint(k)
		if w == "" {
			return fmt.Sprintf("animations: [{ trigger: on_entity_change, preset: blink, while: {...} }], with while one of LCARdS's state, not_state, above, at_least, below or at_most (it has none for %q)", k)
		}
		entries = append(entries, "{ trigger: on_entity_change, preset: blink, while: { "+w+" } }")
	}
	return "animations: [" + strings.Join(entries, ", ") + "]"
}

// whileHint is one of LCARdS's state keys as a while condition, or "".
func whileHint(key string) string {
	name, arg, _ := strings.Cut(key, ":")
	switch name {
	case "above", "below", "at_least", "at_most":
		return name + ": " + arg
	case "between", "between_exclusive":
		lo, hi, ok := strings.Cut(arg, ":")
		if !ok {
			return ""
		}
		if name == "between" {
			return "at_least: " + lo + ", at_most: " + hi
		}
		return "above: " + lo + ", below: " + hi
	case "zero":
		return "at_least: 0, at_most: 0"
	case "active", "inactive", "non_zero":
		return ""
	}
	return "state: " + strconv.Quote(key)
}

func (m *migration) control(n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		return
	}
	m.renames(n, controlRenames)
	for _, k := range []string{"domain", "on", "off"} {
		if i := keyIndex(n, k); i >= 0 {
			m.fail(n.Content[i].Line, "%s is tap_action, as in Home Assistant and LCARdS: leave it out to toggle the entity as Home Assistant does, or write tap_action: { action: perform-action, perform_action: domain.service }", k)
		}
	}
	for _, k := range []string{"active_states", "inactive_states"} {
		if i := keyIndex(n, k); i >= 0 {
			m.fail(n.Content[i].Line, "%s is state_classification, as in LCARdS: { active: [...], inactive: [...], else: active }", k)
		}
	}
}

func (m *migration) button(n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		return
	}
	m.renames(n, buttonRenames)
	if i := keyIndex(n, "page"); i >= 0 {
		m.fail(n.Content[i].Line, "page is tap_action, as in Home Assistant and LCARdS: tap_action: { action: navigate, navigation_path: /%s }", n.Content[i+1].Value)
	}
}

// renames refuses a mapping's older names, saying what they are called.
func (m *migration) renames(n *yaml.Node, rs []rename) {
	for _, r := range rs {
		if i := keyIndex(n, r.old); i >= 0 {
			m.fail(n.Content[i].Line, "%s is %s, as in %s: rename it", r.old, r.new, r.whose)
		}
	}
}

func keyIndex(n *yaml.Node, key string) int {
	if n == nil || n.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func valueAt(n *yaml.Node, key string) *yaml.Node {
	if i := keyIndex(n, key); i >= 0 {
		return n.Content[i+1]
	}
	return nil
}

func each(n *yaml.Node, f func(*yaml.Node)) {
	if n.Kind == yaml.SequenceNode {
		for _, c := range n.Content {
			f(c)
		}
	}
}

func eachValue(n *yaml.Node, f func(*yaml.Node)) {
	if n.Kind == yaml.MappingNode {
		for i := 1; i < len(n.Content); i += 2 {
			f(n.Content[i])
		}
	}
}

// ── state keys ──────────────────────────────────────────────

// activeStates are the states LCARdS counts as active.
var activeStates = toSet([]string{"on", "open", "playing", "home", "heat", "cool", "auto", "fan_only", "dry", "locked",
	"armed_home", "armed_away", "armed_night", "armed_vacation", "armed_custom_bypass",
	"cleaning", "mowing", "docked", "returning", "paused", "active", "above_horizon"})

// Classification is LCARdS's state_classification: which states count as
// active. Active and Inactive add to and override LCARdS's list; Else is
// where every other state goes.
type Classification struct {
	Active, Inactive map[string]bool
	ElseActive       bool
}

// IsActive reports whether a state counts as active: never unavailable or
// unknown, then the classification's lists, then LCARdS's.
func (c Classification) IsActive(state string) bool {
	switch {
	case noValue(state):
		return false
	case c.Active[state]:
		return true
	case c.Inactive[state]:
		return false
	case activeStates[state]:
		return true
	}
	return c.ElseActive
}

// stateKey is one of LCARdS's state keys, as a test of a raw state.
func stateKey(key string) (func(raw string) bool, error) {
	num := func(s string) (float64, error) {
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
		if err != nil {
			return 0, fmt.Errorf("%q: %q is not a number", key, s)
		}
		return f, nil
	}
	value := func(test func(float64) bool) func(string) bool {
		return func(raw string) bool {
			f, ok := view.Num(raw)
			return ok && test(f)
		}
	}
	name, arg, hasArg := strings.Cut(key, ":")
	if hasArg {
		switch name {
		case "above", "below", "at_least", "at_most":
			n, err := num(arg)
			if err != nil {
				return nil, err
			}
			return value(map[string]func(float64) bool{
				"above":    func(f float64) bool { return f > n },
				"below":    func(f float64) bool { return f < n },
				"at_least": func(f float64) bool { return f >= n },
				"at_most":  func(f float64) bool { return f <= n },
			}[name]), nil
		case "between", "between_exclusive":
			lo, hi, ok := strings.Cut(arg, ":")
			if !ok {
				return nil, fmt.Errorf("%q: write %s:A:B", key, name)
			}
			a, err := num(lo)
			if err != nil {
				return nil, err
			}
			b, err := num(hi)
			if err != nil {
				return nil, err
			}
			if name == "between" {
				return value(func(f float64) bool { return f >= a && f <= b }), nil
			}
			return value(func(f float64) bool { return f > a && f < b }), nil
		}
	}
	switch key {
	case "zero":
		return value(func(f float64) bool { return f == 0 }), nil
	case "non_zero":
		return value(func(f float64) bool { return f != 0 }), nil
	case "active":
		return func(raw string) bool { return Classification{}.IsActive(strings.TrimSpace(raw)) }, nil
	case "inactive":
		return func(raw string) bool {
			s := strings.TrimSpace(raw)
			return !noValue(s) && !Classification{}.IsActive(s)
		}, nil
	case "unavailable":
		return func(raw string) bool { return noValue(strings.TrimSpace(raw)) }, nil
	case "default":
		return nil, fmt.Errorf(`"default" is LCARdS's color when no key matches: it isn't a state to alert on`)
	}
	return func(raw string) bool { return strings.TrimSpace(raw) == key }, nil
}

// ── toggling ────────────────────────────────────────────────

// toggleOff are the states Home Assistant's toggle turns on from; any other
// state it turns off.
var toggleOff = toSet([]string{"closed", "locked", "off"})

// toggleService is the service Home Assistant's toggle calls for an entity
// domain, to turn it on or off.
func toggleService(domain string, on bool) (string, string) {
	pick := func(a, b string) string {
		if on {
			return a
		}
		return b
	}
	switch domain {
	case "group":
		return "homeassistant", pick("turn_on", "turn_off")
	case "lock":
		return domain, pick("unlock", "lock")
	case "cover":
		return domain, pick("open_cover", "close_cover")
	case "valve":
		return domain, pick("open_valve", "close_valve")
	case "button", "input_button":
		return domain, "press"
	case "scene":
		return domain, "turn_on"
	}
	return domain, pick("turn_on", "turn_off")
}

// refusedActions are tap_action actions that need Home Assistant's
// frontend, or are its older names, and why.
var refusedActions = map[string]string{
	"call-service":   "Home Assistant's older name for perform-action",
	"more-info":      "it opens Home Assistant's more-info dialog, which a console doesn't have",
	"assist":         "it opens Home Assistant's Assist dialog, which a console doesn't have",
	"url":            "a console stays on its page",
	"fire-dom-event": "it signals Home Assistant's frontend, which a console doesn't run",
}

// ── colors ──────────────────────────────────────────────────

var (
	//go:embed ha-lcars-colors.json
	haLCARSColorsJSON []byte
	//go:embed lcards-colors.json
	lcardsColorsJSON []byte

	// haLCARSColors are HA-LCARS's named colors (lcars-orange → hex) and
	// the role tokens of its default theme (lcars-ui-primary → hex), from
	// tools/halcars.
	haLCARSColors struct{ Palette, Roles map[string]string }
	// lcardsColors are LCARdS's palette (orange-dark → hex), from
	// tools/lcardsslider.
	lcardsColors map[string]string
)

func init() {
	if err := json.Unmarshal(haLCARSColorsJSON, &haLCARSColors); err != nil {
		panic("site: ha-lcars-colors.json: " + err.Error())
	}
	if err := json.Unmarshal(lcardsColorsJSON, &lcardsColors); err != nil {
		panic("site: lcards-colors.json: " + err.Error())
	}
}

// cssColorNames are CSS's named colors.
var cssColorNames = toSet(strings.Fields(`aliceblue antiquewhite aqua aquamarine azure beige bisque black
	blanchedalmond blue blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue
	cornsilk crimson cyan darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki
	darkmagenta darkolivegreen darkorange darkorchid darkred darksalmon darkseagreen darkslateblue
	darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue dimgray dimgrey
	dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray
	green greenyellow grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush
	lawngreen lemonchiffon lightblue lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen
	lightgrey lightpink lightsalmon lightseagreen lightskyblue lightslategray lightslategrey
	lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue
	mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise
	mediumvioletred midnightblue mintcream mistyrose moccasin navajowhite navy oldlace olive
	olivedrab orange orangered orchid palegoldenrod palegreen paleturquoise palevioletred papayawhip
	peachpuff peru pink plum powderblue purple rebeccapurple red rosybrown royalblue saddlebrown salmon
	sandybrown seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen
	steelblue tan teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen transparent`))

// cssNum is a number in a color function: a percentage, or an angle.
const cssNum = `[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:%|deg|rad|grad|turn)?`

var (
	colorFuncRe = regexp.MustCompile(`^(rgb|rgba|hsl|hsla)\((.*)\)$`)
	// colorArgsRe are a color function's arguments: 3 or 4 numbers, with
	// commas. Nothing else may be in them: a color reaches a page's styles,
	// and a template's comes from Home Assistant's states.
	colorArgsRe = regexp.MustCompile(`^\s*` + cssNum + `(?:\s*,\s*` + cssNum + `){2,3}\s*$`)
	varRe       = regexp.MustCompile(`^var\(\s*--([a-zA-Z0-9-]+)\s*(?:,\s*(.+?))?\s*\)$`)
	lcardsFuncs = []string{"alpha", "darken", "lighten", "saturate", "desaturate", "mix", "base"}
)

// resolveColor turns a color as the site file writes it into CSS an old
// browser reads, or says why it can't.
// ResolveColor is a color setting as CSS, or why it isn't a color: the
// check every color written out or given by a template passes.
func ResolveColor(c string) (string, error) { return resolveColor(c) }

func resolveColor(c string) (string, error) {
	c = strings.TrimSpace(c)
	lc := strings.ToLower(c)
	switch {
	case contains(Palette, c):
		return "var(--" + c + ")", nil
	case hexRe.MatchString(c):
		return c, nil
	case cssColorNames[lc]:
		return lc, nil
	}
	if m := colorFuncRe.FindStringSubmatch(lc); m != nil {
		if !strings.Contains(m[2], ",") {
			return "", fmt.Errorf("color %q: write it with commas, %s(255, 153, 0), which old browsers read", c, m[1])
		}
		if !colorArgsRe.MatchString(m[2]) {
			return "", fmt.Errorf("color %q: %s() takes 3 or 4 numbers, like %s(255, 153, 0)", c, m[1], m[1])
		}
		return c, nil
	}
	if m := varRe.FindStringSubmatch(c); m != nil {
		return resolveVar(c, m[1], m[2])
	}
	if strings.HasPrefix(c, "theme:") || c == "match-light" {
		return "", fmt.Errorf("color %q needs LCARdS running in the browser: use a palette name, var(--lcars-…), var(--lcards-…) or #hex", c)
	}
	for _, f := range lcardsFuncs {
		if strings.HasPrefix(lc, f+"(") {
			return "", fmt.Errorf("color %q: LCARdS works out %s() in the browser; write the color it gives as #hex", c, f)
		}
	}
	return "", fmt.Errorf("color %q: use a palette name (e.g. gold), var(--lcars-…), var(--lcards-…), a CSS color name, rgb(…) or #hex", c)
}

// resolveVar resolves var(--name, fallback): HA-LCARS's and LCARdS's named
// colors become their colors; HA-LCARS's role tokens follow an HA-LCARS
// theme and otherwise take its default theme's; any other variable is the
// theme's, with its fallback resolved.
func resolveVar(c, name, fallback string) (string, error) {
	fb := ""
	if fallback != "" {
		r, err := resolveColor(fallback)
		if err != nil {
			return "", err
		}
		fb = r
	}
	if role, ok := haLCARSColors.Roles[name]; ok {
		if fb == "" {
			fb = role
		}
		return "var(--" + name + ", " + fb + ")", nil
	}
	if hex, ok := haLCARSColors.Palette[name]; ok {
		return hex, nil
	}
	if short, ok := strings.CutPrefix(name, "lcards-"); ok {
		if hex, ok := lcardsColors[short]; ok {
			return hex, nil
		}
		if fb != "" {
			return fb, nil
		}
		return "", fmt.Errorf("color %q: LCARdS has no color --%s%s", c, name, suggest(short, keys(lcardsColors)))
	}
	if strings.HasPrefix(name, "lcars-") {
		if fb != "" {
			return fb, nil
		}
		return "", fmt.Errorf("color %q: HA-LCARS has no color --%s%s", c, name, suggestPrefixed("lcars-", name, haLCARSColors.Palette))
	}
	if fb != "" {
		return "var(--" + name + ", " + fb + ")", nil
	}
	return "var(--" + name + ")", nil
}

func suggestPrefixed(prefix, name string, m map[string]string) string {
	s := suggest(name, keys(m))
	if s == "" {
		return ""
	}
	return strings.Replace(s, `"`+prefix, `"--`+prefix, 1)
}
