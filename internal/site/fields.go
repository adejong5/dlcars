package site

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Templates in settings (#85): an item's, a control's or an entity
// button's setting may be a template, whose result the server puts in
// its place each time it draws the element. The site file's literal stays
// the setting's value while the template has none.

// Fields are a setting's templates, by where they are written in it:
// name, min, states.on, segments.0.color, animations.1.while.
type Fields map[string]Template

// Kind is what a templated setting's result must be.
type Kind int

const (
	KindText   Kind = iota // any text
	KindInt                // a whole number
	KindNumber             // a number
	KindColor              // a color, as the site file writes one
	KindBool               // true or false (Truthy)
)

func (k Kind) String() string {
	return [...]string{"text", "a whole number", "a number", "a color", "true or false"}[k]
}

// Check reports whether a template's result s is a k, and says why not.
// A color's check is what keeps a result that isn't one out of a page's
// styles.
func Check(k Kind, s string) error {
	v := strings.TrimSpace(s)
	switch k {
	case KindInt:
		if _, err := strconv.Atoi(v); err != nil {
			if f, err := strconv.ParseFloat(v, 64); err != nil || f != float64(int(f)) {
				return fmt.Errorf("%q is not a whole number", s)
			}
		}
	case KindNumber:
		if _, err := strconv.ParseFloat(v, 64); err != nil {
			return fmt.Errorf("%q is not a number", s)
		}
	case KindColor:
		if _, err := resolveColor(v); err != nil || v == "" {
			return fmt.Errorf("%q is not a color", s)
		}
	case KindBool:
		if _, ok := Truthy(v); !ok {
			return fmt.Errorf("%q is not true or false", s)
		}
	}
	return nil
}

// Truthy reads a template's result as true or false, as JavaScript's
// String and Jinja2's write them, or as a state: true, on, yes, 1; false,
// off, no, 0, or nothing. ok is false for any other text.
func Truthy(s string) (v, ok bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "on", "yes", "1":
		return true, true
	case "false", "off", "no", "0", "":
		return false, true
	}
	return false, false
}

// Value is a templated setting's result for the element that shows it:
// the text to use, or false to keep the site file's value.
type Value func(key string, t Template, k Kind) (string, bool)

// Templates are the fields' templates, by key order.
func (f Fields) Templates() []Template {
	keys := make([]string, 0, len(f))
	for k := range f {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Template, len(keys))
	for i, k := range keys {
		out[i] = f[k]
	}
	return out
}

// rawTemplate is a setting's text that is written as a template, taken
// out of its mapping before the mapping is decoded.
type rawTemplate struct {
	src  string
	line int
}

// takeTemplates takes out of mapping n the settings among keys whose
// values are written as templates, so that a setting decoded as a number
// or a list may be one, and returns them by key with prefix before it.
func takeTemplates(n *yaml.Node, prefix string, keys ...string) map[string]rawTemplate {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	var out map[string]rawTemplate
	for i := 0; i+1 < len(n.Content); {
		k, v := n.Content[i], n.Content[i+1]
		if v.Kind == yaml.ScalarNode && contains(keys, k.Value) && looksTemplate(v) {
			if out == nil {
				out = map[string]rawTemplate{}
			}
			out[prefix+k.Value] = rawTemplate{v.Value, v.Line}
			n.Content = append(n.Content[:i], n.Content[i+2:]...)
			continue
		}
		i += 2
	}
	return out
}

// looksTemplate reports whether a scalar is written as a template: a
// string that is [[[ … ]]], Jinja2, or text with a token (one that can't
// be worked out included, for its error).
func looksTemplate(v *yaml.Node) bool {
	if v.Tag != "!!str" && v.Tag != "" {
		return false
	}
	_, ok, _ := ParseTemplate(v.Value, "sensor.x", 0)
	return ok
}

// joinRaw adds b's templates to a.
func joinRaw(a, b map[string]rawTemplate) map[string]rawTemplate {
	if len(b) == 0 {
		return a
	}
	if a == nil {
		a = map[string]rawTemplate{}
	}
	for k, v := range b {
		a[k] = v
	}
	return a
}

// fields parses a setting's templates, with entity as theirs, and binds
// them to the variables in scope.
func (b *builder) fields(raw map[string]rawTemplate, entity, where string) Fields {
	if len(raw) == 0 {
		return nil
	}
	out := Fields{}
	for k, r := range raw {
		t, _, err := ParseTemplate(r.src, entity, r.line)
		if err == nil {
			err = t.bind(b.vars)
		}
		if err != nil {
			b.add(r.line, "%s%s: %v", where, k, err)
			continue
		}
		out[k] = t
	}
	return out
}

// Resolve is the control with its templates' results (val): its name,
// and whether it is lit, by active's true or false; while active has no
// result, LCARdS's active states decide.
func (c Control) Resolve(val Value) Control {
	if len(c.Fields) == 0 {
		return c
	}
	if t, ok := c.Fields["name"]; ok {
		if v, ok := val("name", t, KindText); ok {
			c.Label = v
		}
	}
	if t, ok := c.Fields["active"]; ok {
		if v, ok := val("active", t, KindBool); ok {
			on, _ := Truthy(v)
			c.ActiveWhen = func(string) bool { return on }
		} else {
			c.ActiveWhen = Classification{}.IsActive
		}
	}
	return c
}

// Resolve is the look with its templates' results (val) for its colors.
func (l ButtonLook) Resolve(val Value) ButtonLook {
	for _, k := range sortedKeys(l.Fields) {
		v, ok := val(k, l.Fields[k], KindColor)
		if !ok {
			continue
		}
		css, err := resolveColor(strings.TrimSpace(v))
		if err != nil {
			continue
		}
		group, state, _ := strings.Cut(k, ".")
		dst := &l.Color
		if group == "text_color" {
			dst = &l.Text
		}
		switch state {
		case "active":
			dst.Active = css
		case "inactive":
			dst.Inactive = css
		case "unavailable":
			dst.Unavailable = css
		}
	}
	return l
}

// Resolve is the entity button with its templates' results (val): its
// name and its states' words. Its look resolves on its own.
func (bt Button) Resolve(val Value) Button {
	if len(bt.Fields) == 0 {
		return bt
	}
	bt.States = maps.Clone(bt.States)
	for _, k := range sortedKeys(bt.Fields) {
		v, ok := val(k, bt.Fields[k], KindText)
		if !ok {
			continue
		}
		if word, ok := strings.CutPrefix(k, "states."); ok {
			if bt.States == nil {
				bt.States = map[string]string{}
			}
			bt.States[word] = v
		} else if k == "name" {
			bt.Label = v
		}
	}
	return bt
}

// Templates are every template the site has, once each, for the server
// to run: its themes', its alert overlay's texts', its items', its
// controls' and their looks', and its entity buttons'.
func (s *Site) Templates() []Template {
	var ts []Template
	seen := map[string]bool{}
	one := func(t Template) {
		if k := t.Key(); !seen[k] {
			seen[k] = true
			ts = append(ts, t)
		}
	}
	add := func(fs Fields) {
		for _, t := range fs.Templates() {
			one(t)
		}
	}
	addTheme := func(t Theme) {
		if !t.Template.IsZero() {
			one(t.Template)
		}
	}
	addTheme(s.Theme)
	if ov := s.Overlay; ov != nil {
		for _, l := range append([]OverlayLook{ov.Look}, slices.Collect(maps.Values(ov.Conditions))...) {
			for _, t := range []Template{l.AlertTextTpl, l.SubTextTpl} {
				if !t.IsZero() {
					one(t)
				}
			}
		}
	}
	for _, c := range s.Controls {
		add(c.Fields)
		add(c.Look.Fields)
	}
	for _, bs := range s.Buttons() {
		for _, b := range bs {
			add(b.Fields)
			add(b.Look.Fields)
		}
	}
	for _, p := range s.Pages {
		addTheme(p.Theme)
		for _, pl := range p.Controls {
			add(pl.Look.Fields)
		}
		for _, col := range p.Sections() {
			for _, sec := range col {
				for _, e := range sec.Elems {
					add(e.Fields)
				}
				for _, g := range sec.Groups {
					for _, pl := range g {
						add(pl.Look.Fields)
					}
				}
			}
		}
	}
	return ts
}
