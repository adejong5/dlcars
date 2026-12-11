package site

import (
	"slices"
	"strings"
	"testing"
)

// TestReferenceCurrent fails when the committed schema or docs tables differ
// from what the loader's rules generate: run go run ./tools/sitedocs.
func TestReferenceCurrent(t *testing.T) {
	stale, err := WriteReference("../..", func(string, []byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) > 0 {
		t.Fatalf("out of date: %s\nrun: go run ./tools/sitedocs", strings.Join(stale, ", "))
	}
}

// Every item setting the loader knows has a reference entry, and vice versa.
func TestReferenceCoversLoader(t *testing.T) {
	documented := map[string]bool{}
	for _, s := range itemSettings {
		documented[s.name] = true
	}
	for kind, fields := range itemFields {
		if kind == KindChart {
			continue
		}
		for _, f := range fields {
			if !documented[f] {
				t.Errorf("item setting %q (%s) has no reference entry", f, kind)
			}
		}
	}
	// A chart's sources, by their own names.
	sources := map[string]bool{}
	for _, s := range sourceSettings {
		sources[s.name] = true
	}
	for _, f := range itemFields[KindChart] {
		if !sources[f] {
			t.Errorf("source setting %q has no reference entry", f)
		}
	}
	for _, s := range sourceSettings {
		f := s.name
		if f != "entity" && f != "preset" && !contains(itemFields[KindChart], f) {
			t.Errorf("source setting %q is documented but the loader doesn't take it", s.name)
		}
	}
	for _, s := range chartSettings {
		if !contains(sectionFields[KindChart], s.name) {
			t.Errorf("chart setting %q is documented but the loader doesn't take it", s.name)
		}
	}
	for _, s := range sliderSettings {
		if !contains(sectionFields[KindSlider], s.name) {
			t.Errorf("slider setting %q is documented but the loader doesn't take it", s.name)
		}
	}
	for _, f := range sectionFields[KindSlider] {
		if f != "heading" && !slices.ContainsFunc(sliderSettings, func(s setting) bool { return s.name == f }) {
			t.Errorf("slider setting %q has no reference entry", f)
		}
	}
	for _, s := range pictureSettings {
		if !contains(sectionFields[KindPicture], s.name) {
			t.Errorf("picture setting %q is documented but the loader doesn't take it", s.name)
		}
	}
	for _, f := range sectionFields[KindPicture] {
		if f != "heading" && !slices.ContainsFunc(pictureSettings, func(s setting) bool { return s.name == f }) {
			t.Errorf("picture setting %q has no reference entry", f)
		}
	}
	controls := yamlFields(&controlYAML{})
	for _, s := range sliderControlSettings {
		if !controls[s.name] {
			t.Errorf("control setting %q is documented but the loader doesn't take it", s.name)
		}
		delete(controls, s.name)
	}
	for f := range controls {
		t.Errorf("control setting %q has no reference entry", f)
	}
	for _, s := range sectionSettings {
		used := s.name == "type"
		for _, fields := range sectionFields {
			used = used || contains(fields, s.name)
		}
		if !used {
			t.Errorf("section setting %q is documented but no kind takes it", s.name)
		}
	}
	for _, k := range SectionKinds {
		if sectionKindDocs[k] == "" {
			t.Errorf("section kind %q has no description", k)
		}
	}
}

func TestUpdateGenerated(t *testing.T) {
	got, err := UpdateGenerated("a\n<!-- generated: palette -->\nSTALE\n<!-- end generated -->\nb\n")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "`african-violet`, `almond`") || strings.Contains(got, "STALE") || !strings.HasSuffix(got, "<!-- end generated -->\nb\n") {
		t.Fatalf("got %q", got)
	}
	if _, err := UpdateGenerated("<!-- generated: nope -->\n<!-- end generated -->\n"); err == nil {
		t.Fatal("unknown region accepted")
	}
}
