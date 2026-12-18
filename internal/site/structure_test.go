package site

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// structureSite writes a section's type, a number, a list and a slug as
// templates, beside templates the site runs itself.
const structureSite = `
variables:
  kind: cells
pages:
  - slug: "{states.input_text.slug.state}"
    title: A
    variables:
      kind: readouts
    columns:
      - - type: "{variables.kind}"
          pill_cols: "{states.input_number.cols.state}"
          items: "{{ states('input_text.items') }}"
        - type: cells
          items:
            - { entity: sensor.x, name: "{states.input_text.name.state}" }
`

// A site with templates in settings that take none otherwise has a
// Structure: its structural templates, bound to the variables in scope,
// and no pages until it is built with their results.
func TestStructure(t *testing.T) {
	st := mustParse(t, structureSite)
	x := st.Structure
	if x == nil || len(st.Pages) != 0 {
		t.Fatalf("structure %v, pages %d", x, len(st.Pages))
	}
	var got []string
	for _, tp := range x.Templates {
		got = append(got, tp.Source)
	}
	if strings.Join(got, "|") != "{states.input_text.slug.state}|{variables.kind}|{states.input_number.cols.state}|{{ states('input_text.items') }}" {
		t.Fatalf("structural templates %q", got)
	}
	if v := x.Templates[1].Vars["kind"].Value; v != "readouts" {
		t.Errorf("{variables.kind} reads %v, want the page's", v)
	}

	s, err := x.Build([]string{"bridge", "cells", "3", `[{ entity: sensor.a }, { entity: sensor.b, name: Hull }]`})
	if err != nil {
		t.Fatal(err)
	}
	p := s.Pages[0]
	sec := p.Cols[0][0]
	if p.Slug != "bridge" || sec.Kind != KindCells || sec.PillCols != 3 || len(sec.Elems) != 2 || sec.Elems[1].Tile.Label != "Hull" {
		t.Errorf("built: slug %q, kind %q, %d items", p.Slug, sec.Kind, len(sec.Elems))
	}
	// The site's own templates are still its own.
	if _, ok := p.Cols[0][1].Elems[0].Fields["name"]; !ok {
		t.Error("an item's name template became structural")
	}
	if s.Structure != nil {
		t.Error("a built site has a structure")
	}
}

// A result that makes a site the file couldn't be is its problems, at the
// template's line; a result written as a template is refused.
func TestStructureBadResults(t *testing.T) {
	x := mustParse(t, structureSite).Structure
	_, err := x.Build([]string{"bridge", "dials", "3", `[{ entity: sensor.a }]`})
	if err == nil || !strings.Contains(err.Error(), "test.yaml:10:") {
		t.Errorf("an unknown type: %v", err)
	}
	_, err = x.Build([]string{"{states.x.y.state}", "cells", "3", `[{ entity: sensor.a }]`})
	if err == nil || !strings.Contains(err.Error(), "test.yaml:5: the template gave") {
		t.Errorf("a result written as a template: %v", err)
	}
	_, err = x.Build([]string{"bridge", "cells", "3", `[{ entity: sensor.a }`})
	if err == nil || !strings.Contains(err.Error(), "test.yaml:12:") {
		t.Errorf("a list that isn't one: %v", err)
	}
	// YAML's escapes are decoded before a list's values are checked.
	for _, list := range []string{
		`[{ entity: sensor.a, name: "\x5b[[ return 1 ]]]" }]`,
		`[{ entity: sensor.a, name: "\x7b{ states('lock.front') }}" }]`,
		`[{ entity: sensor.a, name: "{states.lock.front.state}" }]`,
	} {
		_, err = x.Build([]string{"bridge", "cells", "3", list})
		if err == nil || !strings.Contains(err.Error(), "written as a template") {
			t.Errorf("a template in a list, %s: %v", list, err)
		}
	}
	// A result can't make a press act.
	for _, key := range []string{"tap_action", "hold_action", "perform_action", "target", "data"} {
		_, err = x.Build([]string{"bridge", "cells", "3", `[{ entity: sensor.a, ` + key + `: { action: perform-action } }]`})
		if err == nil || !strings.Contains(err.Error(), "holds "+key) {
			t.Errorf("%s in a list: %v", key, err)
		}
	}
}

// A site whose templates are all where the file takes them is built
// once, with them, and has no structure.
func TestNoStructure(t *testing.T) {
	st := mustParse(t, `
pages:
  - slug: a
    title: "{states.sensor.x.state}"
    columns: [[{ type: cells, items: [{ entity: sensor.x, name: "{{ states('sensor.y') }}" }] }]]
`)
	if st.Structure != nil || len(st.Pages) != 1 || st.Pages[0].Slug != "a" {
		t.Fatalf("structure %v, pages %d", st.Structure, len(st.Pages))
	}
}

// A build reads again only the image files that changed since the last.
func TestStructureImages(t *testing.T) {
	hull := strings.Replace(testSVG, "orange", "teal", 1)
	path := pictureSite(t, map[string][]byte{"deck.svg": []byte(testSVG), "hull.svg": []byte(hull)},
		`{ type: picture, image: deck.svg }`,
		`{ type: picture, image: "{states.input_text.plan.state}" }`)
	st, err := LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	x := st.Structure
	if x == nil {
		t.Fatal("no structure")
	}
	images := func(s *Site) (deck, other *Image) {
		secs := s.Pages[0].Cols[0]
		return secs[0].Picture.Image, secs[1].Picture.Image
	}
	first, err := x.Build([]string{"hull.svg"})
	if err != nil {
		t.Fatal(err)
	}
	deck1, hull1 := images(first)
	again, err := x.Build([]string{"hull.svg"})
	if err != nil {
		t.Fatal(err)
	}
	if deck2, hull2 := images(again); deck2 != deck1 || hull2 != hull1 {
		t.Error("an image file that didn't change was read again")
	}
	bigger := strings.Replace(testSVG, `fill="orange"`, `fill="orange" stroke="red"`, 1)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), ImageDir, "deck.svg"), []byte(bigger), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := x.Build([]string{"hull.svg"})
	if err != nil {
		t.Fatal(err)
	}
	if deck3, hull3 := images(changed); deck3 == deck1 || deck3.Name == deck1.Name || hull3 != hull1 {
		t.Errorf("after deck.svg changed: deck %v (was %v), hull kept %v", deck3.Name, deck1.Name, hull3 == hull1)
	}
	if _, ok := changed.Images[deck1.Name]; ok {
		t.Error("the site still has the old deck.svg")
	}
}
