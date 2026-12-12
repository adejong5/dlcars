package server

import (
	"regexp"
	"testing"

	"github.com/adejong5/dlcars/internal/site"
)

// A readout stack's value slot is as wide as its widest value: a word for
// a state, or a number in its range.
func TestReadoutValueWidth(t *testing.T) {
	st, err := site.Parse("ro.yaml", []byte(`
pages:
  - slug: ro
    title: Readouts
    columns:
      - - type: readouts
          items:
            - { entity: binary_sensor.shuttle_bay, name: Shuttle Bay, states: { "on": OCCUPIED, "off": EMPTY } }
            - { entity: sensor.demo_temperature, name: Temp, unit: "°F" }
        - type: readouts
          items:
            - { entity: sensor.demo_temperature, name: Temp, unit: "°F" }
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("ro", "ro.yaml", st)
	body := get(t, srv.Handler(), "/ro/ro", nil)
	got := regexp.MustCompile(`<div class="readout-stack" style="([^"]*)"`).FindAllStringSubmatch(body, -1)
	if len(got) != 2 {
		t.Fatalf("%d readout stacks with a style, want 2", len(got))
	}
	for i, want := range []string{"--ro-value-w:calc(8.00ch &#43; 0.7rem)", "--ro-value-w:calc(4.00ch &#43; 0.7rem)"} {
		if got[i][1] != want {
			t.Errorf("stack %d: style %q, want %q", i, got[i][1], want)
		}
	}
}
