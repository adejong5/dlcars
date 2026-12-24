package site

import (
	"maps"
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
  - path: a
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
  - path: a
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
  - path: a
    title: A
    quick_actions: [lamp, { control: lamp, color: red }]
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
		{"unknown variable", `
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x, name: "{variables.deck}" }] }]]
`, "there are no variables here"},
		{"link color", `
sidebar:
  - { name: A, tap_action: { action: navigate, navigation_path: /a }, color: "{states.input_text.c.state}" }
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`, "a page link's or a label's colors take no templates"},
		{"heading entity", `
pages:
  - path: a
    title: A
    columns: [[{ heading: "{entity.state}", type: cells, items: [{ entity: sensor.x }] }]]
`, "heading: {entity.state}: there is no entity here"},
		{"active and inactive", `
controls:
  c: { name: C, entity: light.c, state_classification: { active: "[[[ return true ]]]", inactive: ["off"] } }
pages:
  - path: a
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

// An entity may be a template: the item, control, entity button or slider
// shows its mirror (Template.ID), whose template the site runs, and its
// other templates' entity is the mirror.
func TestEntityTemplates(t *testing.T) {
	st := mustParse(t, `
variables:
  room: bridge
controls:
  lamp: { name: Lamp, entity: "light.{variables.room}" }
sidebar:
  - { entity: "{{ 'binary_sensor.' ~ variables.room ~ '_door' }}" }
pages:
  - path: a
    title: A
    columns:
      - - type: cells
          items:
            - entity: "[[[ return 'sensor.' + variables.room + '_temp' ]]]"
              name: "{entity.attributes.friendly_name}"
        - type: slider
          entity: "light.{variables.room}"
`)
	e := st.Pages[0].Cols[0][0].Elems[0]
	if e.EntityTpl == nil || !IsMirror(e.Entity) || e.Entity != e.EntityTpl.ID() {
		t.Fatalf("item: entity %q, template %+v", e.Entity, e.EntityTpl)
	}
	if e.EntityTpl.Of.Syntax != SyntaxJS || e.EntityTpl.Of.Vars["room"].Value != "bridge" {
		t.Errorf("item: the entity's template %+v", e.EntityTpl.Of)
	}
	if e.Fields["name"].Entity != e.Entity {
		t.Errorf("the name's entity is %q, want the mirror %q", e.Fields["name"].Entity, e.Entity)
	}
	c := st.Controls[0]
	if c.EntityTpl == nil || !IsMirror(c.Entity) || c.Domain != "" || c.Press != PressToggle {
		t.Errorf("control: %+v", c)
	}
	sl := st.Pages[0].Cols[0][1].Slider
	if sl.EntityTpl == nil || sl.Entity != c.Entity {
		t.Errorf("slider: entity %q, want the control's mirror %q (the same template)", sl.Entity, c.Entity)
	}
	bt := st.Sidebar[0]
	if bt.EntityTpl == nil || bt.EntityTpl.Of.Syntax != SyntaxJinja {
		t.Errorf("entity button: %+v", bt)
	}
	ids := map[string]bool{}
	for _, tp := range st.Templates() {
		ids[tp.ID()] = true
	}
	for _, id := range []string{e.Entity, c.Entity, bt.Entity} {
		if !ids[id] {
			t.Errorf("the site's templates leave out %s", id)
		}
	}
	if ps := CheckEntities(st, map[string]string{}); len(ps) != 0 {
		t.Errorf("a templated entity is checked as an id: %v", ps)
	}

	for _, c := range []struct{ name, src, want string }{
		{"entity in its own template", `
controls:
  c: { name: C, entity: "light.{entity.state}" }
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`, "there is no entity here"},
	} {
		_, err := Parse("t.yaml", []byte(c.src))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// A perform-action's settings may be templates, worked out at the press:
// perform_action, data at any depth, and target ids.
func TestCallTemplates(t *testing.T) {
	st := mustParse(t, `
controls:
  warmer:
    name: Warmer
    entity: climate.bridge
    tap_action:
      action: perform-action
      perform_action: "{{ 'climate.set_temperature' }}"
      data:
        temperature: "[[[ return Number(entity.attributes.temperature) + 1 ]]]"
        hvac_mode: heat
        rgb: [255, "{states.input_number.green.state}", 0]
        note: "{states.input_text.note.state}"
      target:
        entity_id: [climate.bridge, "{{ states('input_text.more') }}"]
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`)
	c := st.Controls[0]
	want := []string{"data.note", "data.rgb.1", "data.temperature", "perform_action", "target.entity_id.1"}
	if got := sortedKeys(c.Call); !slices.Equal(got, want) {
		t.Fatalf("call templates %v, want %v", got, want)
	}
	if c.Call["data.temperature"].Entity != "climate.bridge" {
		t.Errorf("a call template's entity is %q", c.Call["data.temperature"].Entity)
	}
	val := func(vals map[string]string) Result {
		return func(key string, _ Template) (string, bool) { v, ok := vals[key]; return v, ok }
	}
	good := map[string]string{"perform_action": "climate.set_temperature", "data.temperature": "21.5",
		"data.rgb.1": "128", "data.note": "warm", "target.entity_id.1": "climate.galley, climate.sickbay"}
	r, err := c.Resolved(val(good))
	if err != nil {
		t.Fatal(err)
	}
	if r.Domain != "climate" || r.Service != "set_temperature" {
		t.Errorf("action %s.%s", r.Domain, r.Service)
	}
	if r.Data["temperature"] != 21.5 || r.Data["hvac_mode"] != "heat" || r.Data["note"] != "warm" {
		t.Errorf("data %v", r.Data)
	}
	if rgb := r.Data["rgb"].([]any); rgb[1] != 128.0 || rgb[0] != 255 {
		t.Errorf("rgb %v", rgb)
	}
	if ids := r.Target["entity_id"].([]string); !slices.Equal(ids, []string{"climate.bridge", "climate.galley", "climate.sickbay"}) {
		t.Errorf("target %v", ids)
	}
	if c.Data["temperature"] == 21.5 || c.Target["entity_id"].([]string)[1] == "climate.galley" {
		t.Error("Resolved changed the control's own settings")
	}
	json := map[string]string{"perform_action": "climate.set_temperature", "data.temperature": "21", "data.rgb.1": "1",
		"data.note": "x", "target.entity_id.1": `["climate.galley"]`}
	if r, err := c.Resolved(val(json)); err != nil || !slices.Equal(r.Target["entity_id"].([]string), []string{"climate.bridge", "climate.galley"}) {
		t.Errorf("a JSON list: %v, %v", r.Target, err)
	}

	for _, bad := range []struct{ key, v, want string }{
		{"perform_action", "warmer", "not an action like light.turn_on"},
		{"target.entity_id.1", "Galley", "not an id like light.bridge"},
	} {
		vals := maps.Clone(good)
		vals[bad.key] = bad.v
		if _, err := c.Resolved(val(vals)); err == nil || !strings.Contains(err.Error(), bad.want) {
			t.Errorf("%s %q: %v, want %q", bad.key, bad.v, err, bad.want)
		}
	}
	vals := maps.Clone(good)
	delete(vals, "data.note")
	if _, err := c.Resolved(val(vals)); err == nil || !strings.Contains(err.Error(), "has no result") {
		t.Errorf("no result: %v", err)
	}
}

// A drawn setting may be a template: a slider's control and the Jinja2 in
// its style and text, a chart's sources and its thresholds and axes, and
// the alert overlay's settings. The site runs each.
func TestDrawnTemplates(t *testing.T) {
	st, err := Parse("t.yaml", []byte(`
alert_overlay:
  display: "{{ 'band' if is_state('sun.sun', 'below_horizon') else 'overlay' }}"
  band: { height: "[[[ return '48px' ]]]" }
  conditions:
    red_alert: { dismiss_mode: "{states.input_select.dismiss.state}" }
pages:
  - path: a
    title: A
    columns:
      - - type: slider
          entity: light.bridge
          control: { min: "{states.input_number.lo.state}", max: 100, locked: "[[[ return false ]]]" }
          text: { name: { content: "{{ states('sensor.demo_temperature') }}" }, state: { content: "[[[ return 'js' ]]]" } }
        - type: chart
          yaxis: [{ min: 0, max: "{states.input_number.top.state}" }]
          style: { thresholds: [{ value: "{states.input_number.limit.state}", label: "[[[ return 'LIMIT' ]]]", color: red }] }
          sources:
            - { entity: "sensor.{states.input_text.which.state}", name: "{states.input_text.label.state}", unit: kW }
`))
	if err != nil {
		t.Fatal(err)
	}
	var sec []Section
	for _, col := range st.Pages[0].Sections() {
		sec = append(sec, col...)
	}
	sl := sec[0].Slider
	if got := slices.Sorted(maps.Keys(sl.Fields)); !slices.Equal(got, []string{"control.locked", "control.min", "text.name.content"}) {
		t.Errorf("slider fields: %v (LCARdS runs its own JavaScript)", got)
	}
	if _, ok := sl.Config["control"].(map[string]any)["min"]; ok {
		t.Error("a templated min is in the config before it has a result")
	}
	ch := sec[1]
	if got := slices.Sorted(maps.Keys(ch.Fields)); !slices.Equal(got, []string{"style.thresholds.0.label", "style.thresholds.0.value", "yaxis.0.max"}) {
		t.Errorf("chart fields: %v", got)
	}
	src := ch.Elems[0]
	if src.EntityTpl == nil || !IsMirror(src.Entity) || ch.Chart.Series[0].Entity != src.Entity {
		t.Errorf("a source's templated entity: %q", src.Entity)
	}
	if got := slices.Sorted(maps.Keys(src.Fields)); !slices.Equal(got, []string{"name"}) {
		t.Errorf("source fields: %v", got)
	}
	ov := st.Overlay
	if got := slices.Sorted(maps.Keys(ov.Look.Fields)); !slices.Equal(got, []string{"band.height", "display"}) {
		t.Errorf("overlay fields: %v", got)
	}
	if got := slices.Sorted(maps.Keys(ov.Conditions["red_alert"].Fields)); !slices.Equal(got, []string{"dismiss_mode"}) {
		t.Errorf("condition fields: %v", got)
	}
	keys := map[string]bool{}
	for _, t := range st.Templates() {
		keys[t.Key()] = true
	}
	for _, fs := range []Fields{sl.Fields, ch.Fields, src.Fields, ov.Look.Fields, ov.Conditions["red_alert"].Fields} {
		for k, tp := range fs {
			if !keys[tp.Key()] {
				t.Errorf("the site doesn't run %s", k)
			}
		}
	}
}

// A slider is drawn with its templates' results in its config: a setting
// without one is left out for LCARdS's default, and a result that isn't
// plain text, or would make the control one the site file couldn't load,
// is refused.
func TestSliderResolved(t *testing.T) {
	sl := &Slider{
		Config: map[string]any{"entity": "light.x", "control": map[string]any{"max": 100.0},
			"style": map[string]any{"track": map[string]any{"color": "{{ x }}"}}, "text": map[string]any{"name": map[string]any{"content": "{{ y }}"}}},
		Fields: Fields{"control.min": {}, "control.step": {}, "control.locked": {}, "style.track.color": {}, "text.name.content": {}},
	}
	cfg, probs := sl.Resolved(result(map[string]string{"control.min": "20", "control.step": "0", "control.locked": "on",
		"style.track.color": "var(--lcars-blue)"}))
	ctl := cfg["control"].(map[string]any)
	if ctl["min"] != 20.0 || ctl["max"] != 100.0 || ctl["locked"] != true || ctl["step"] != nil {
		t.Errorf("control: %v", ctl)
	}
	if len(probs) != 1 || !strings.Contains(probs[0], "control.step") {
		t.Errorf("problems: %v", probs)
	}
	if c := cfg["style"].(map[string]any)["track"].(map[string]any)["color"]; c != "var(--lcars-blue)" {
		t.Errorf("style: %v", c)
	}
	if _, ok := cfg["text"].(map[string]any)["name"].(map[string]any)["content"]; ok {
		t.Error("a text with no result is in the config")
	}
	if _, ok := sl.Config["control"].(map[string]any)["min"]; ok {
		t.Error("resolving changed the site's config")
	}
	for _, v := range []string{"[[[ return 1 ]]]", "{states.sensor.x.state}", "{{ 1 }}", "a [[[ b"} {
		if Check(KindPlain, v) == nil {
			t.Errorf("%q passes as plain text", v)
		}
	}
	if Check(KindPlain, "21 °C {not a token}") != nil {
		t.Error("plain text with braces is refused")
	}
	_, probs = sl.Resolved(result(map[string]string{"control.min": "100"}))
	if len(probs) != 1 || !strings.Contains(probs[0], "min and max") {
		t.Errorf("min equal to max: %v", probs)
	}
}

// A chart is drawn with its templates' results: its sources' entities and
// settings, and its thresholds and axes. A threshold whose value has no
// result isn't drawn, and an axis whose results don't make one is fitted
// to the data.
func TestResolveChart(t *testing.T) {
	st, err := Parse("t.yaml", []byte(`
pages:
  - path: a
    title: A
    columns:
      - - type: chart
          yaxis: [{ min: "{states.input_number.lo.state}", max: 10 }]
          style: { thresholds: [{ value: "{states.input_number.a.state}", color: "{states.input_text.c.state}" }, { value: 5 }, { value: "{states.input_number.b.state}" }] }
          sources:
            - { entity: "sensor.{states.input_text.which.state}", name: "{states.input_text.label.state}", color: "{states.input_text.c.state}" }
            - { entity: sensor.y }
`))
	if err != nil {
		t.Fatal(err)
	}
	sec := st.Pages[0].Sections()[0][0]
	vals := map[string]string{"yaxis.0.min": "2", "style.thresholds.0.value": "7", "style.thresholds.0.color": "blue",
		"name": "POWER", "color": "red"}
	sp, probs := ResolveChart(*sec.Chart, sec.Elems, sec.Fields, result(vals), func(e Elem) string { return "sensor.power" })
	if len(probs) > 0 {
		t.Errorf("problems: %v", probs)
	}
	if s := sp.Series[0]; s.Entity != "sensor.power" || s.Label != "POWER" || s.Color == "" || sp.Series[1].Entity != "sensor.y" {
		t.Errorf("series: %+v", sp.Series)
	}
	if len(sp.Thresholds) != 2 || sp.Thresholds[0].Value != 7 || sp.Thresholds[0].Color == "" || sp.Thresholds[1].Value != 5 {
		t.Errorf("thresholds: %+v", sp.Thresholds)
	}
	if a := sp.Axes[0]; *a.Min != 2 || *a.Max != 10 {
		t.Errorf("axis: %v %v", *a.Min, *a.Max)
	}
	if len(sec.Chart.Thresholds) != 3 || sec.Chart.Axes[0].Min != nil || IsEntityID(sec.Chart.Series[0].Entity) && !IsMirror(sec.Chart.Series[0].Entity) {
		t.Error("resolving changed the site's chart")
	}
	vals["yaxis.0.min"] = "12"
	sp, probs = ResolveChart(*sec.Chart, sec.Elems, sec.Fields, result(vals), func(Elem) string { return "" })
	if len(probs) != 1 || !strings.Contains(probs[0], "yaxis") || sp.Axes[0].Min != nil || sp.Axes[0].Max != nil {
		t.Errorf("min above max: %v %+v", probs, sp.Axes[0])
	}
	if !IsMirror(sp.Series[0].Entity) {
		t.Errorf("a source whose template names no entity yet: %q", sp.Series[0].Entity)
	}
}

// The alert overlay's settings take their templates' results when an alert
// shows it; a condition's setting, written or templated, replaces the
// overlay's.
func TestOverlayResolve(t *testing.T) {
	st, err := Parse("t.yaml", []byte(`
alert_overlay:
  display: "{states.input_text.display.state}"
  dismiss_mode: "{states.input_text.dismiss.state}"
  band: { position: "{states.input_text.pos.state}", emblem: "{states.input_boolean.emblem.state}" }
  conditions:
    red_alert: { display: overlay }
    yellow_alert: { auto_dismiss_seconds: "{states.input_number.secs.state}" }
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`))
	if err != nil {
		t.Fatal(err)
	}
	ov := st.Overlay
	if _, ok := ov.For("red_alert").Fields["display"]; ok {
		t.Error("a condition's written display keeps the overlay's template")
	}
	if _, ok := ov.Look.Fields["display"]; !ok {
		t.Error("a condition changed the overlay's own templates")
	}
	l, probs := ov.For("yellow_alert").Resolve(result(map[string]string{"display": "band", "dismiss_mode": "sideways",
		"band.position": "25%", "band.emblem": "off", "auto_dismiss_seconds": "30"}))
	if l.Display != "band" || l.DismissMode != "dismiss" || l.BandPosition != "25%" || !l.NoEmblem || l.AutoSeconds != 30 {
		t.Errorf("resolved: %+v", l)
	}
	if len(probs) != 1 || !strings.HasPrefix(probs[0], "dismiss_mode:") {
		t.Errorf("problems: %v", probs)
	}
}

// Page-level texts and a section's color written as templates go into
// Fields, with what shows until they have results.
func TestSlotTemplates(t *testing.T) {
	st, err := Parse("t.yaml", []byte(`
title: "{states.input_text.ship.state}"
sidebar:
  - { name: "{states.input_text.link.state}", tap_action: { action: navigate, navigation_path: /a } }
  - { name: Galley }
pages:
  - path: a
    title: "{{ states('input_text.title') }}"
    columns:
      - - type: readouts
          heading: "[[[ return 'Helm' ]]]"
          color: "{states.input_text.hue.state}"
          items: [{ entity: sensor.x }]
  - path: b
    title: B
    banner: "{states.input_text.banner.state}"
    columns: [[{ type: readouts, heading: Ops, color: red, items: [{ entity: sensor.x }] }]]
`))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := st.Fields["site"]; !ok || st.Label != "LCARS" || !st.Named {
		t.Errorf("site: %v %q %v", st.Fields, st.Label, st.Named)
	}
	a, b := st.Pages[0], st.Pages[1]
	if _, ok := a.Fields["title"]; !ok || a.Title != "a" || !a.AutoBanner || a.Banner != "LCARS • A" {
		t.Errorf("page a: %v title %q banner %q auto %v", a.Fields, a.Title, a.Banner, a.AutoBanner)
	}
	if _, ok := b.Fields["banner"]; !ok || b.Banner != "" || b.AutoBanner {
		t.Errorf("page b: %v banner %q auto %v", b.Fields, b.Banner, b.AutoBanner)
	}
	sec := a.Cols[0][0]
	if len(sec.Head) != 2 || sec.Heading != "" || sec.Color != "" {
		t.Errorf("section a: head %v heading %q color %q", sec.Head, sec.Heading, sec.Color)
	}
	if sec := b.Cols[0][0]; len(sec.Head) != 0 || sec.Heading != "Ops" || sec.Color == "" {
		t.Errorf("section b: head %v heading %q color %q", sec.Head, sec.Heading, sec.Color)
	}
	if bt := st.Sidebar[0]; bt.Fields["name"].Source != "{states.input_text.link.state}" || bt.Label != "" {
		t.Errorf("link: %v %q", bt.Fields, bt.Label)
	}
	if bt := st.Sidebar[1]; len(bt.Fields) != 0 || bt.Label != "Galley" {
		t.Errorf("label: %v %q", bt.Fields, bt.Label)
	}
	n := 0
	for _, tp := range st.Templates() {
		if tp.Syntax != SyntaxEntity {
			n++
		}
	}
	if n != 6 {
		t.Errorf("%d templates to run, want 6", n)
	}
}

// Layout settings written as templates go into Layout, or a page link's
// Fields, and take their defaults until they have results; a templated
// link counts as linking any page.
func TestLayoutTemplates(t *testing.T) {
	st, err := Parse("t.yaml", []byte(`
sidebar:
  - { name: Go, tap_action: { action: navigate, navigation_path: "/{states.input_text.target.state}" } }
pages:
  - path: a
    title: A
    screen: "{states.input_text.screen.state}"
    columns:
      - width: "{states.input_text.width.state}"
        sections:
          - { type: chart, height: "[[[ return '12rem' ]]]", sources: [{ entity: sensor.x }] }
          - { type: slider, entity: light.x, width: "{{ states('input_text.w') }}" }
          - { type: picture, image_entity: camera.x, height: "{states.input_text.h.state}", tap_action: { action: navigate, navigation_path: "/{states.input_text.p.state}" } }
  - path: b
    title: B
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range st.Warnings {
		if strings.Contains(w.Msg, "no link") {
			t.Errorf("warning %q", w.Msg)
		}
	}
	a := st.Pages[0]
	if len(a.Layout) != 2 || a.Screen != DefaultScreen || a.ColWidths[0] != "" {
		t.Errorf("page: layout %v screen %v widths %v", a.Layout, a.Screen, a.ColWidths)
	}
	col := a.Cols[0]
	if _, ok := col[0].Layout["height"]; !ok || col[0].Chart.Height != "" {
		t.Errorf("chart: %v %q", col[0].Layout, col[0].Chart.Height)
	}
	if _, ok := col[1].Layout["width"]; !ok || col[1].Slider.Width != "" {
		t.Errorf("slider: %v %q, want the column's width until a result", col[1].Layout, col[1].Slider.Width)
	}
	if len(col[2].Layout) != 2 || col[2].Picture.Page != "" || col[2].Picture.Height != "" {
		t.Errorf("picture: %v %+v", col[2].Layout, col[2].Picture)
	}
	if bt := st.Sidebar[0]; !bt.Nav || bt.Page != "" || bt.Label != "Go" {
		t.Errorf("link: %+v", bt)
	}
}

// A size is at most four of the largest screen's width in each unit.
func TestLengthLimits(t *testing.T) {
	for v, want := range map[string]bool{"30720": true, "30721": false, "30720px": true, "99999999px": false, "1e9": false,
		"1920rem": true, "1921em": false, "400vh": true, "100000vh": false, "12rem": true, "0": false} {
		if _, ok := ParseLength(v); ok != want {
			t.Errorf("%s: %v, want %v", v, ok, want)
		}
	}
}
