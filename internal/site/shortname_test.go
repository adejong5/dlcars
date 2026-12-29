package site

import (
	"errors"
	"strings"
	"testing"
)

// A short name loads beside a name on a control, a sidebar's buttons and
// items, from a preset too; without a name, the default name stands.
func TestShortName(t *testing.T) {
	s := mustParse(t, `
presets:
  short: { short_name: ENG PRE }
controls:
  eng: { name: Main Engineering Lights, short_name: ENG LTS, entity: light.engineering }
  live: { name: Bridge, short_name: "{{ states('input_text.short') }}", entity: light.bridge }
panels:
  - buttons:
      - { name: Main Engineering, short_name: ENG, tap_action: { action: navigate, navigation_path: /a } }
      - { short_name: OPS, tap_action: { action: navigate, navigation_path: /a } }
      - { entity: binary_sensor.deck_motion, short_name: DM }
pages:
  - path: a
    title: Operations
    columns:
      - - type: readouts
          items:
            - { entity: sensor.warp_core, name: Warp Core Temperature, short_name: CORE }
            - { entity: sensor.warp_core, name: Warp Core, preset: short }
            - { entity: sensor.warp_core, name: Warp Core, preset: short, short_name: WC }
        - type: cells
          items: [{ entity: sensor.x, short_name: X }]
        - type: bars
          items: [{ entity: sensor.x, short_name: X, max: 1 }]
        - type: meters
          items: [{ entity: sensor.x, short_name: X, max: 1 }]
`)
	if c := s.Controls[0]; c.Label != "Main Engineering Lights" || c.Short != "ENG LTS" {
		t.Errorf("control: %q %q", c.Label, c.Short)
	}
	if c := s.Controls[1]; c.Short != "" || c.Fields["short_name"].Source == "" {
		t.Errorf("templated short name: %q %v", c.Short, c.Fields)
	}
	bs := s.Pages[0].Panels[0].Buttons
	if bs[0].Label != "Main Engineering" || bs[0].Short != "ENG" || bs[1].Label != "" || bs[1].Short != "OPS" || bs[2].Short != "DM" {
		t.Errorf("buttons: %+v", bs)
	}
	ro := s.Pages[0].Cols[0][0].Elems
	for i, want := range []string{"CORE", "ENG PRE", "WC"} {
		if ro[i].Readout.Short != want {
			t.Errorf("readout %d: short %q, want %q", i, ro[i].Readout.Short, want)
		}
	}
	secs := s.Pages[0].Cols[0]
	if secs[1].Elems[0].Tile.Short != "X" || secs[2].Elems[0].Bar.Short != "X" || secs[3].Elems[0].Meter.Short != "X" {
		t.Errorf("cells, bars, meters: %+v %+v %+v", secs[1].Elems[0].Tile, secs[2].Elems[0].Bar, secs[3].Elems[0].Meter)
	}
}

// An item's short name written as a template takes its result; one that
// gives nothing leaves the name.
func TestShortNameTemplate(t *testing.T) {
	s := mustParse(t, strings.Replace(page, "{ entity: sensor.x }", `{ entity: sensor.x, name: Deck, short_name: "{{ states('input_text.short') }}" }`, 1))
	e := s.Pages[0].Cols[0][0].Elems[0]
	for _, c := range []struct{ result, want string }{{"D1", "D1"}, {"", ""}} {
		out, probs := e.Resolve(func(key string, _ Template, _ Kind) (string, bool) { return c.result, key == "short_name" })
		if len(probs) > 0 || out.Tile.Short != c.want || out.Tile.Label != "Deck" {
			t.Errorf("result %q: %q %q %v", c.result, out.Tile.Label, out.Tile.Short, probs)
		}
	}
}

// An empty short name, a short name on a control's button, and one on an
// item whose section shows no names are errors.
func TestShortNameProblems(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"control", "controls:\n  a: { name: A, short_name: \"\", entity: light.a }\n", "short_name is empty"},
		{"button", "panels:\n  - buttons:\n      - { name: A, short_name: \" \" }\n" + page, "short_name is empty"},
		{"item", strings.Replace(page, "{ entity: sensor.x }", `{ entity: sensor.x, short_name: "" }`, 1), "short_name is empty"},
		{"preset", "presets:\n  p: { short_name: \"\" }\n" + page, "short_name is empty"},
		{"control button", "controls:\n  a: { name: A, entity: light.a }\npanels:\n  - buttons:\n      - { control: a, short_name: A }\n" + page,
			"a control button shows its control's short name; set it under controls"},
		{"cascade", strings.Replace(strings.Replace(page, "type: cells", "type: cascade", 1), "{ entity: sensor.x }", "{ entity: sensor.x, short_name: X }", 1),
			`"short_name" does not apply to a cascade item`},
	}
	for _, c := range cases {
		_, err := Parse("test.yaml", []byte(c.src))
		var errs *Errors
		if !errors.As(err, &errs) || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}
