package site

import (
	"slices"
	"strings"
	"testing"
)

// ChangedPages finds the pages a new build changed, or that every page did.
func TestChangedPages(t *testing.T) {
	const file = `
site: Demo
pages:
  - slug: a
    title: A
    columns: [[{ type: readouts, items: [{ entity: sensor.demo_temperature }] }]]
  - slug: b
    title: B
    columns: [[{ type: chart, sources: [{ entity: sensor.demo_power }] }]]
  - slug: c
    title: C
    columns: [[{ type: readouts, items: [{ entity: light.bridge }] }]]
`
	base := mustParse(t, file)
	for _, tc := range []struct {
		name, from, to string
		all            bool
		changed        []string
	}{
		{"the same file", "", "", false, nil},
		{"one page's section", "sensor.demo_power", "sensor.demo_humidity", false, []string{"b"}},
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
