package site

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// The alert overlay's settings, as LCARdS's alert overlay card takes them
// (custom:lcards-alert-overlay), less what only a browser running LCARdS
// draws.

// overlayYAML is alert_overlay: false, or the card's settings.
type overlayYAML struct {
	off        bool
	look       lookYAML
	Conditions map[string]lookYAML `yaml:"conditions"`
	line       int
	keys       map[string]int
}

// lookYAML is the settings the card and each of its conditions take.
type lookYAML struct {
	DismissMode string           `yaml:"dismiss_mode"`
	AutoSeconds *float64         `yaml:"auto_dismiss_seconds"`
	Display     string           `yaml:"display"`
	Band        *alertBandYAML   `yaml:"band"`
	AlertButton *alertButtonYAML `yaml:"alert_button"`
	line        int
	keys        map[string]int
}

type alertBandYAML struct {
	Position string `yaml:"position"`
	Height   string `yaml:"height"`
	Emblem   *bool  `yaml:"emblem"`
	line     int
	keys     map[string]int
}

type alertButtonYAML struct {
	Text struct {
		AlertText *textYAML `yaml:"alert_text"`
		SubText   *textYAML `yaml:"sub_text"`
	} `yaml:"text"`
}

type textYAML struct {
	Content string `yaml:"content"`
}

// overlayHints answer LCARdS's settings the consoles don't draw.
var overlayHints = map[string]string{
	"layers":   "the consoles dim the page behind the alert; LCARdS's screen effects need a browser running LCARdS",
	"backdrop": "the consoles dim the page behind the alert; LCARdS's screen effects need a browser running LCARdS",
	"width":    "the consoles size the symbol as LCARdS's default does, 60% of the screen's width and 50% of its height",
	"height":   "the consoles size the symbol as LCARdS's default does, 60% of the screen's width and 50% of its height",
	"position": "the consoles show the symbol in the middle of the screen; display: band puts it in a band at band.position",
	"content":  "a card of your own needs a browser running LCARdS; alert_button changes the symbol's text",
	"type":     "alert_overlay is the card's settings without its type",
}

func (o *overlayYAML) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var on bool
		if err := n.Decode(&on); err != nil || on {
			return lineErr{n.Line, "alert_overlay: false turns the overlay off; otherwise give its settings"}
		}
		o.off, o.line = true, n.Line
		return nil
	}
	if err := hint(n, overlayHints); err != nil {
		return err
	}
	// the card's own settings, and its conditions
	type plain struct {
		DismissMode string              `yaml:"dismiss_mode"`
		AutoSeconds *float64            `yaml:"auto_dismiss_seconds"`
		Display     string              `yaml:"display"`
		Band        *alertBandYAML      `yaml:"band"`
		AlertButton *alertButtonYAML    `yaml:"alert_button"`
		Conditions  map[string]lookYAML `yaml:"conditions"`
	}
	var p plain
	keys, err := strictDecode(n, &p, "alert_overlay")
	if err != nil {
		return err
	}
	o.look = lookFields{p.DismissMode, p.AutoSeconds, p.Display, p.Band, p.AlertButton}.look()
	o.look.line, o.look.keys = n.Line, keys
	o.Conditions, o.line, o.keys = p.Conditions, n.Line, keys
	return nil
}

// lookFields are lookYAML's settings, for decoding inline.
type lookFields struct {
	DismissMode string           `yaml:"dismiss_mode"`
	AutoSeconds *float64         `yaml:"auto_dismiss_seconds"`
	Display     string           `yaml:"display"`
	Band        *alertBandYAML   `yaml:"band"`
	AlertButton *alertButtonYAML `yaml:"alert_button"`
}

func (f lookFields) look() lookYAML {
	return lookYAML{DismissMode: f.DismissMode, AutoSeconds: f.AutoSeconds, Display: f.Display, Band: f.Band, AlertButton: f.AlertButton}
}

func (l *lookYAML) UnmarshalYAML(n *yaml.Node) error {
	if err := hint(n, overlayHints); err != nil {
		return err
	}
	var f lookFields
	keys, err := strictDecode(n, &f, "an alert condition")
	if err != nil {
		return err
	}
	*l = f.look()
	l.line, l.keys = n.Line, keys
	return nil
}

func (b *alertBandYAML) UnmarshalYAML(n *yaml.Node) error {
	type plain alertBandYAML
	hints := map[string]string{}
	for _, k := range []string{"dash_width", "dash_gap", "dash_radius", "animation", "speed", "phase", "emblem_scale", "color"} {
		hints[k] = "the consoles draw LCARdS's band with its default dashes and colors; they take position, height and emblem"
	}
	if err := hint(n, hints); err != nil {
		return err
	}
	keys, err := strictDecode(n, (*plain)(b), "band")
	if err != nil {
		return err
	}
	b.line, b.keys = n.Line, keys
	return nil
}

func (a *alertButtonYAML) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return lineErr{n.Line, "alert_button must be a mapping of settings"}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Value != "text" {
			return lineErr{k.Line, fmt.Sprintf("unknown setting %q in alert_button: the consoles take the symbol's text, text.alert_text.content and text.sub_text.content", k.Value)}
		}
		if v.Kind != yaml.MappingNode {
			return lineErr{v.Line, "alert_button text must be a mapping of text fields"}
		}
		for j := 0; j+1 < len(v.Content); j += 2 {
			f, fv := v.Content[j], v.Content[j+1]
			var t textYAML
			if _, err := strictDecode(fv, &t, "alert_button text "+f.Value); err != nil {
				return err
			}
			if messageTemplate.MatchString(t.Content) {
				t.Content = MessageHelper
			} else if strings.Contains(t.Content, "{{") || strings.Contains(t.Content, "[[[") || strings.Contains(t.Content, "{entity") {
				return lineErr{fv.Line, "a template needs a browser running LCARdS; write the text, or show the alert message helper with {{ states('input_text.lcards_alert_message') }}"}
			}
			switch f.Value {
			case "alert_text":
				a.Text.AlertText = &t
			case "sub_text":
				a.Text.SubText = &t
			default:
				return lineErr{f.Line, fmt.Sprintf("unknown text field %q in alert_button: the symbol's are alert_text and sub_text", f.Value)}
			}
		}
	}
	return nil
}

// MessageHelper is the text of the alert symbol that shows the alert
// message helper, input_text.lcards_alert_message, or the condition's own
// text while it is empty.
const MessageHelper = "\x00message"

// messageTemplate is LCARdS's template for the alert message helper.
var messageTemplate = regexp.MustCompile(`^\{\{-?\s*states\(\s*['"]input_text\.lcards_alert_message['"]\s*\)\s*-?\}\}$`)

var (
	bandPctRe = regexp.MustCompile(`^(100|[1-9]?[0-9])%$`)
	pxRe      = regexp.MustCompile(`^([1-9][0-9]{0,2})(px)?$`)
)

// overlay checks the alert overlay's settings and builds them.
func (b *builder) overlay(o *overlayYAML) *AlertOverlay {
	if o == nil {
		return nil
	}
	if o.off {
		return &AlertOverlay{Off: true}
	}
	out := &AlertOverlay{Look: b.look(o.look, "alert_overlay")}
	for mode, l := range o.Conditions {
		if !alertConditions[mode] {
			b.add(l.line, "condition %q: the conditions are red_alert, yellow_alert, blue_alert, gray_alert and black_alert", mode)
			continue
		}
		if out.Conditions == nil {
			out.Conditions = map[string]OverlayLook{}
		}
		out.Conditions[mode] = b.look(l, "condition "+mode)
	}
	return out
}

// alertConditions are the alert modes an overlay shows.
var alertConditions = map[string]bool{"red_alert": true, "yellow_alert": true, "blue_alert": true, "gray_alert": true, "black_alert": true}

func (b *builder) look(l lookYAML, where string) OverlayLook {
	var out OverlayLook
	switch l.DismissMode {
	case "", "dismiss", "reset", "auto-dismiss", "auto-reset":
		out.DismissMode = l.DismissMode
	default:
		b.add(at(l.keys, "dismiss_mode", l.line), "%s: dismiss_mode %q: use dismiss, reset, auto-dismiss or auto-reset", where, l.DismissMode)
	}
	if l.AutoSeconds != nil {
		if s := *l.AutoSeconds; s < 1 || s != float64(int(s)) || s > 86400 {
			b.add(at(l.keys, "auto_dismiss_seconds", l.line), "%s: auto_dismiss_seconds is a whole number of seconds, at least 1", where)
		} else {
			out.AutoSeconds = int(s)
		}
	}
	switch l.Display {
	case "", "overlay", "band":
		out.Display = l.Display
	default:
		b.add(at(l.keys, "display", l.line), "%s: display %q: use overlay or band", where, l.Display)
	}
	if bd := l.Band; bd != nil {
		switch p := bd.Position; {
		case p == "", p == "top", p == "center", p == "bottom", bandPctRe.MatchString(p):
			out.BandPosition = p
		default:
			b.add(at(bd.keys, "position", bd.line), "%s: band position %q: use top, center, bottom or a percentage of the screen's height (75%%)", where, p)
		}
		if bd.Height != "" {
			if m := pxRe.FindStringSubmatch(bd.Height); m != nil {
				out.BandHeight, _ = strconv.Atoi(m[1])
			} else {
				b.add(at(bd.keys, "height", bd.line), "%s: band height %q: give it in px (48px)", where, bd.Height)
			}
		}
		out.NoEmblem = bd.Emblem != nil && !*bd.Emblem
	}
	if a := l.AlertButton; a != nil {
		if t := a.Text.AlertText; t != nil {
			out.AlertText = t.Content
		}
		if t := a.Text.SubText; t != nil {
			out.SubText = t.Content
		}
	}
	return out
}
