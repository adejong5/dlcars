package site

import (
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
}
