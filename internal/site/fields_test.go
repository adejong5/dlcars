package site

import (
	"slices"
	"strings"
	"testing"
)

// result is a Value that gives each key's text in vals, and nothing for
// any other.
func result(vals map[string]string) Value {
	return func(key string, _ Template, k Kind) (string, bool) {
		v, ok := vals[key]
		if ok && Check(k, v) != nil {
			return "", false
		}
		return v, ok
	}
}

// An item's settings may be templates: they count as written, the
// defaults stand in until they have results, and Resolve puts the
// results in.
func TestItemTemplates(t *testing.T) {
	st := mustParse(t, `
variables:
  top: 90
pages:
  - slug: a
    title: A
    variables:
      deck: Bridge
    columns:
      - - type: meters
          items:
            - entity: sensor.demo_temperature
              name: "{variables.deck} {entity.attributes.friendly_name}"
              min: "[[[ return 10 ]]]"
              max: "{{ states('input_number.top') }}"
              segments:
                - { from: 0, color: blue }
                - { from: "{states.input_number.warm.state}", color: "[[[ return 'red' ]]]" }
        - type: cells
          items:
            - entity: binary_sensor.door
              states: { "on": "{{ 'OPEN' }}", "off": SHUT }
              animations:
                - { preset: blink, trigger: on_entity_change, while: "[[[ return entity.state === 'on' ]]]" }
`)
	m := st.Pages[0].Cols[0][0].Elems[0]
	keys := slices.Sorted(func(yield func(string) bool) {
		for k := range m.Fields {
			if !yield(k) {
				return
			}
		}
	})
	want := []string{"max", "min", "name", "segments.1.color", "segments.1.from"}
	if !slices.Equal(keys, want) {
		t.Fatalf("meter fields %v, want %v", keys, want)
	}
	if m.Meter.Max != 1 || m.Meter.Label != "" {
		t.Errorf("before results: max %v, label %q", m.Meter.Max, m.Meter.Label)
	}
	if name := m.Fields["name"]; name.Entity != "sensor.demo_temperature" || name.Vars["deck"].Value != "Bridge" || name.Syntax != SyntaxToken {
		t.Errorf("name's template %+v", name)
	}
	r, probs := m.Resolve(result(map[string]string{"name": "Bridge temp", "min": "10", "max": "90", "segments.1.from": "70", "segments.1.color": "red"}))
	if len(probs) > 0 {
		t.Fatal(probs)
	}
	if r.Meter.Label != "Bridge temp" || r.Meter.Min != 10 || r.Meter.Max != 90 || len(r.Meter.Colors) != 2 || r.Meter.Colors[1].From != 70 || r.Meter.Colors[1].Color != "var(--red)" {
		t.Errorf("resolved %+v", r.Meter)
	}
	if len(r.Fields) != len(m.Fields) {
		t.Error("Resolve lost the fields")
	}
	// Results that don't make an item leave it as it was.
	same, probs := m.Resolve(result(map[string]string{"min": "95", "max": "90"}))
	if len(probs) == 0 || !strings.Contains(probs[0], "max must be greater than min") || same.Meter.Max != m.Meter.Max {
		t.Errorf("max below min: %v, %+v", probs, same.Meter)
	}
	// A result that isn't a number is no result: the default stays.
	if r, _ := m.Resolve(result(map[string]string{"max": "lots"})); r.Meter.Max != 1 {
		t.Errorf("max %q: %v", "lots", r.Meter.Max)
	}

	c := st.Pages[0].Cols[0][1].Elems[0]
	if _, ok := c.Fields["states.on"]; !ok || c.Fields["animations.0.while"].Syntax != SyntaxJS {
		t.Fatalf("cell fields %v", c.Fields)
	}
	if a := c.Tile.Animations[0]; a.While == nil || a.While("on") {
		t.Error("a while template without a result plays")
	}
	r, _ = c.Resolve(result(map[string]string{"states.on": "OPEN", "animations.0.while": "true"}))
	if got := r.Tile.Format("on"); got != "OPEN" {
		t.Errorf("states.on resolved: %q", got)
	}
	if got := r.Tile.Format("off"); got != "SHUT" {
		t.Errorf("states.off kept: %q", got)
	}
	if a := r.Tile.Animations[0]; !a.While("off") {
		t.Error("while true doesn't play")
	}
}

// A preset's template is the item's unless the item writes the setting:
// as a value, or as a template of its own.
func TestPresetTemplates(t *testing.T) {
	st := mustParse(t, `
presets:
  named: { name: "{entity.attributes.friendly_name}", unit: "{{ 'x' }}" }
pages:
  - slug: a
    title: A
    columns: [[{ type: cells, items: [
      { entity: sensor.a, preset: named },
      { entity: sensor.b, preset: named, name: Plain },
      { entity: sensor.c, preset: named, name: "[[[ return 'own' ]]]" } ] }]]
`)
	es := st.Pages[0].Cols[0][0].Elems
	if es[0].Fields["name"].Syntax != SyntaxToken || es[0].Fields["name"].Entity != "sensor.a" {
		t.Errorf("the preset's template: %+v", es[0].Fields)
	}
	if _, ok := es[1].Fields["name"]; ok || es[1].Tile.Label != "Plain" {
		t.Errorf("a value over the preset's template: %+v, %q", es[1].Fields, es[1].Tile.Label)
	}
	if _, ok := es[1].Fields["unit"]; !ok {
		t.Error("the preset's other template went")
	}
	if es[2].Fields["name"].Syntax != SyntaxJS {
		t.Errorf("a template over the preset's: %+v", es[2].Fields["name"])
	}
}

// A control's name, state_classification's active and colors may be
// templates; a place's own color replaces the control's template, and a
// page link's color takes none.
func TestControlTemplates(t *testing.T) {
	st := mustParse(t, `
controls:
  lamp:
    name: "{{ state_attr('light.lamp', 'friendly_name') }}"
    entity: light.lamp
    state_classification: { active: "[[[ return entity.attributes.brightness > 100 ]]]" }
    color: "[[[ return entity.state === 'on' ? 'orange' : 'blue' ]]]"
    text_color: { inactive: "{states.input_text.ink.state}" }
sidebar:
  - control: lamp
  - { entity: binary_sensor.door, name: "{{ 'Door' }}", states: { "on": "{{ 'OPEN' }}" } }
pages:
  - slug: a
    title: A
    controls: [lamp, { control: lamp, color: red }]
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`)
	c := st.Controls[0]
	if c.Fields["name"].Syntax != SyntaxJinja || c.Fields["active"].Entity != "light.lamp" {
		t.Fatalf("control fields %+v", c.Fields)
	}
	if _, ok := c.Look.Fields["color.active"]; !ok {
		t.Errorf("look fields %v", c.Look.Fields)
	}
	if _, ok := c.Look.Fields["text_color.inactive"]; !ok {
		t.Errorf("look fields %v", c.Look.Fields)
	}
	if _, ok := st.Pages[0].Controls[1].Look.Fields["color.active"]; ok {
		t.Error("a place's own color kept the control's template")
	}
	if _, ok := st.Pages[0].Controls[1].Look.Fields["text_color.inactive"]; !ok {
		t.Error("a place lost the control's other template")
	}
	r := c.Resolve(result(map[string]string{"name": "Lamp", "active": "false"}))
	if r.Label != "Lamp" || r.Active("on") {
		t.Errorf("resolved: %q, lit on: %v", r.Label, r.Active("on"))
	}
	if r := c.Resolve(result(nil)); !r.Active("on") || r.Active("off") {
		t.Error("without a result, LCARdS's active states don't decide")
	}
	l := c.Look.Resolve(result(map[string]string{"color.active": "orange", "text_color.inactive": "not a color"}))
	if l.Color.Active != "var(--orange)" || l.Text.Inactive != "" {
		t.Errorf("look resolved %+v", l)
	}
	door := st.Sidebar[1]
	if door.Fields["name"].Entity != "binary_sensor.door" {
		t.Fatalf("entity button fields %+v", door.Fields)
	}
	if r := door.Resolve(result(map[string]string{"name": "Door", "states.on": "OPEN"})); r.Label != "Door" || r.States["on"] != "OPEN" {
		t.Errorf("entity button resolved %+v", r)
	}
	if n := len(st.Templates()); n != 6 {
		t.Errorf("%d templates, want 6: each once", n)
	}
}

// Where a template can't go, or is wrong, the file doesn't load.
func TestTemplateProblems(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"chart source", `
presets:
  p: { name: "{entity.state}" }
pages:
  - slug: a
    title: A
    columns: [[{ type: chart, sources: [{ entity: sensor.x, preset: p }] }]]
`, "name: a chart's sources take no templates"},
		{"unknown variable", `
pages:
  - slug: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x, name: "{variables.deck}" }] }]]
`, "there are no variables here"},
		{"link color", `
sidebar:
  - { name: A, tap_action: { action: navigate, navigation_path: /a }, color: "{states.input_text.c.state}" }
pages:
  - slug: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`, "a page link's or a label's colors take no templates"},
		{"heading", `
pages:
  - slug: a
    title: A
    columns: [[{ heading: "{{ states('sun.sun') }}", type: cells, items: [{ entity: sensor.x }] }]]
`, "a section's heading takes no template yet"},
		{"active and inactive", `
controls:
  c: { name: C, entity: light.c, state_classification: { active: "[[[ return true ]]]", inactive: ["off"] } }
pages:
  - slug: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`, "a template for active decides alone"},
	} {
		_, err := Parse("t.yaml", []byte(c.src))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// A result is checked as what its setting takes.
func TestCheck(t *testing.T) {
	for _, c := range []struct {
		k    Kind
		v    string
		good bool
	}{
		{KindInt, "2", true}, {KindInt, "2.0", true}, {KindInt, "2.5", false},
		{KindNumber, " 71.5 ", true}, {KindNumber, "warm", false},
		{KindColor, "red", true}, {KindColor, "#ff0000", true}, {KindColor, "red; background: url(x)", false}, {KindColor, "", false},
		{KindBool, "True", true}, {KindBool, "off", true}, {KindBool, "maybe", false},
		{KindText, "anything", true},
	} {
		if err := Check(c.k, c.v); (err == nil) != c.good {
			t.Errorf("%s %q: %v", c.k, c.v, err)
		}
	}
}

// A color result carries nothing past its color into a page's styles.
func TestColorCarriesNoCSS(t *testing.T) {
	for _, c := range []string{
		"rgb(1,1,1);background-image:url(https://example.com/b);position:fixed",
		"rgb(1,1,1) ; z-index: 99; color: rgb(1,1,1)",
		"rgba(1, 2, 3, 0.5) url(x)",
		"var(--x, rgb(1,1,1);top:0)",
		"var(--x, red);top:0;color:var(--y)",
		"hsl(1, 2%, 3%, 4, 5)",
		"red; top: 0",
	} {
		if Check(KindColor, c) == nil {
			t.Errorf("%q passes as a color", c)
		}
	}
	for _, c := range []string{"rgb(255, 153, 0)", "rgba(255,153,0,.5)", "hsl(30deg, 100%, 50%)", "hsla(30, 100%, 50%, 0.5)", "var(--lcars-ui-primary, rgb(1, 2, 3))", "#f90", "gold", "Red"} {
		if err := Check(KindColor, c); err != nil {
			t.Errorf("%q: %v", c, err)
		}
	}
}
