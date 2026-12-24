package site

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// ChangedPages finds the pages a new build changed, or that every page did.
func TestChangedPages(t *testing.T) {
	// Controls, tiles' states and float_precision, and animations' while
	// are kept as code, which compares only as written.
	const file = `
title: Demo
controls:
  lamp: { name: Lamp, entity: light.bridge }
pages:
  - path: a
    title: A
    quick_actions: [lamp]
    columns: [[{ type: readouts, items: [{ entity: sensor.demo_temperature, float_precision: 1 }] }]]
  - path: b
    title: B
    columns: [[{ type: chart, sources: [{ entity: sensor.demo_power }] }]]
  - path: c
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
		{"a slug", "path: c", "path: cargo", true, nil},
		{"the site's name", "title: Demo", "title: Deck", true, nil},
	} {
		st := mustParse(t, strings.Replace(file, tc.from, tc.to, 1))
		all, changed := ChangedPages(base, st)
		if all != tc.all || !slices.Equal(changed, tc.changed) {
			t.Errorf("%s: all %v, changed %v; want %v, %v", tc.name, all, changed, tc.all, tc.changed)
		}
	}
	less := mustParse(t, file[:strings.Index(file, "  - path: c")])
	if all, _ := ChangedPages(base, less); !all {
		t.Error("a page gone: not every page")
	}
}

// Two loads of a site read its image files again: a picture compares by
// its file's content.
func TestChangedPagesPictures(t *testing.T) {
	path := pictureSite(t, map[string][]byte{"deck.svg": []byte(testSVG)}, `{ type: picture, image: deck.svg }`)
	load := func() *Site {
		t.Helper()
		st, err := LoadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return st
	}
	first, again := load(), load()
	if first.Pages[0].Cols[0][0].Picture.Image == again.Pages[0].Cols[0][0].Picture.Image {
		t.Fatal("the same image read twice is one")
	}
	if all, changed := ChangedPages(first, again); all || changed != nil {
		t.Errorf("the same file again: all %v, changed %v", all, changed)
	}
	bigger := strings.Replace(testSVG, `fill="orange"`, `fill="teal"`, 1)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), ImageDir, "deck.svg"), []byte(bigger), 0o644); err != nil {
		t.Fatal(err)
	}
	if all, changed := ChangedPages(first, load()); all || !slices.Equal(changed, []string{"plan"}) {
		t.Errorf("a changed image: all %v, changed %v", all, changed)
	}
}
