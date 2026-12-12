package server

import (
	"regexp"
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/site"
)

// An end beside another pill in its row is square; the other ends are
// chosen by the seed, the same every time; a pill alone is rounded.
func TestPillCorners(t *testing.T) {
	if got := pillCorners("a", 0, 1, 3, ""); got != " round-l round-r" {
		t.Errorf("a pill alone: %q, want both ends rounded", got)
	}
	for _, tc := range []struct {
		name       string
		i, n, cols int
		l, r       bool // whether each end may be rounded
	}{
		{"one across", 1, 3, 1, true, true},
		{"two across, left", 2, 4, 0, true, false},
		{"two across, right", 3, 4, 0, false, true},
		{"two across, alone in the last row", 4, 5, 0, true, true},
		{"three across, left", 3, 6, 3, true, false},
		{"three across, middle", 4, 6, 3, false, false},
		{"three across, right", 5, 6, 3, false, true},
		{"three across, the last row's second", 4, 5, 3, false, true},
	} {
		seen := map[string]bool{}
		for k := range 64 {
			seed := strings.Repeat("x", k)
			got := pillCorners(seed, tc.i, tc.n, tc.cols, "")
			if got != pillCorners(seed, tc.i, tc.n, tc.cols, "") {
				t.Fatalf("%s: seed %q gives different corners", tc.name, seed)
			}
			seen[got] = true
		}
		for got := range seen {
			if !tc.l && strings.Contains(got, "round-l") {
				t.Errorf("%s: %q rounds the left end, beside another pill", tc.name, got)
			}
			if !tc.r && strings.Contains(got, "round-r") {
				t.Errorf("%s: %q rounds the right end, beside another pill", tc.name, got)
			}
		}
		want := 1
		if tc.l {
			want *= 2
		}
		if tc.r {
			want *= 2
		}
		if len(seen) != want {
			t.Errorf("%s: %d shapes over 64 seeds, want %d", tc.name, len(seen), want)
		}
	}
}

// Cells and controls get their corner classes in the page; a panel's pill
// has the same corners on every page.
func TestPillCornersRendered(t *testing.T) {
	st, err := site.Parse("pc.yaml", []byte(`
controls:
  bridge: { entity: light.bridge, name: Bridge }
panels:
  - - type: cells
      items:
        - { entity: binary_sensor.deck_1_motion, name: Deck 1 }
        - { entity: binary_sensor.deck_2_motion, name: Deck 2 }
pages:
  - slug: one
    title: One
    columns:
      - - type: controls
          groups: [[bridge]]
  - slug: two
    title: Two
    columns:
      - - type: cells
          pill_cols: 1
          items:
            - { entity: binary_sensor.deck_3_motion, name: Deck 3 }
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("pc", "pc.yaml", st)
	one := get(t, srv.Handler(), "/pc/one", nil)
	two := get(t, srv.Handler(), "/pc/two", nil)
	cells := regexp.MustCompile(`<div class="(pill[^"]*)" id=`)
	a, b := cells.FindAllStringSubmatch(one, -1), cells.FindAllStringSubmatch(two, -1)
	if len(a) != 2 || len(b) != 3 {
		t.Fatalf("%d and %d cells, want 2 and 3", len(a), len(b))
	}
	for i := range a {
		if a[i][1] != b[i][1] {
			t.Errorf("panel pill %d: %q on one page, %q on the other", i, a[i][1], b[i][1])
		}
	}
	if got := b[2][1]; got != "pill round-l round-r" {
		t.Errorf("a cell alone in its section: class %q, want both ends rounded", got)
	}
	if !strings.Contains(one, `<span class="toggle-slot round-l round-r" sse-swap="pill-bridge-0">`) {
		t.Error("a control alone in its group isn't rounded at both ends")
	}
}

// A pill's rounded setting wins over the layout, on a cell (directly or
// from a preset) and on a control in a section's group.
func TestPillRounded(t *testing.T) {
	st, err := site.Parse("pr.yaml", []byte(`
presets:
  capped: { rounded: left }
controls:
  bridge: { entity: light.bridge, name: Bridge }
  galley: { entity: light.galley, name: Galley }
pages:
  - slug: pr
    title: Rounded
    columns:
      - - type: cells
          pill_cols: 3
          items:
            - { entity: binary_sensor.demo_wan, name: WAN, rounded: none }
            - { entity: sensor.demo_gateway, name: Gateway, rounded: both }
            - { entity: switch.demo_filter, name: Filter, preset: capped }
        - type: controls
          groups: [[bridge, { control: galley, rounded: right }]]
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("pr", "pr.yaml", st)
	body := get(t, srv.Handler(), "/pr/pr", nil)
	got := regexp.MustCompile(`<div class="(pill[^"]*)" id=`).FindAllStringSubmatch(body, -1)
	want := []string{"pill", "pill round-l round-r", "pill round-l"}
	if len(got) != len(want) {
		t.Fatalf("%d cells, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i][1] != w {
			t.Errorf("cell %d: class %q, want %q", i, got[i][1], w)
		}
	}
	if !strings.Contains(body, `<span class="toggle-slot round-r" sse-swap="pill-galley-0">`) {
		t.Error("galley's place doesn't round only its right end")
	}
}
