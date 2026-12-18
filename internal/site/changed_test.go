package site

import (
	"slices"
	"strings"
	"testing"
)

// ChangedPages finds the pages a new build changed, or that every page did.
func TestChangedPages(t *testing.T) {
	// Controls, tiles' states and float_precision, and animations' while
	// are kept as code, which compares only as written.
	const file = `
site: Demo
controls:
  lamp: { name: Lamp, entity: light.bridge }
pages:
  - slug: a
    title: A
    controls: [lamp]
    columns: [[{ type: readouts, items: [{ entity: sensor.demo_temperature, float_precision: 1 }] }]]
  - slug: b
    title: B
    columns: [[{ type: chart, sources: [{ entity: sensor.demo_power }] }]]
  - slug: c
    title: C
    columns:
      - - type: cells
          items:
            - entity: binary_sensor.door
              states: { "on": OPEN, "off": SHUT }
              animations: [{ trigger: on_entity_change, preset: blink, while: { state: "on" } }]
`
	base := mustParse(t, file)
	for _, tc := range []struct {
		name, from, to string
		all            bool
		changed        []string
	}{
		{"the same file", "", "", false, nil},
		{"one page's section", "sensor.demo_power", "sensor.demo_humidity", false, []string{"b"}},
		{"a tile's states", "SHUT", "CLOSED", false, []string{"c"}},
		{"an animation's while", `while: { state: "on" }`, `while: { state: "off" }`, false, []string{"c"}},
		{"a float_precision", "float_precision: 1", "float_precision: 2", false, []string{"a"}},
		{"a control", "entity: light.bridge }", "entity: light.galley }", true, nil},
		{"a title, in every sidebar", "title: C", "title: Cargo", true, nil},
		{"a slug", "slug: c", "slug: cargo", true, nil},
		{"the site's name", "site: Demo", "site: Deck", true, nil},
	} {
		st := mustParse(t, strings.Replace(file, tc.from, tc.to, 1))
		all, changed := ChangedPages(base, st)
		if all != tc.all || !slices.Equal(changed, tc.changed) {
			t.Errorf("%s: all %v, changed %v; want %v, %v", tc.name, all, changed, tc.all, tc.changed)
		}
	}
	less := mustParse(t, file[:strings.Index(file, "  - slug: c")])
	if all, _ := ChangedPages(base, less); !all {
		t.Error("a page gone: not every page")
	}
}
