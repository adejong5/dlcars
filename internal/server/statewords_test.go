package server

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/ha"
)

// wordsSite shows state words in each place a page draws them.
const wordsSite = `
controls:
  bridge: { name: Bridge, entity: light.bridge, show_state: true }
sidebar:
  - { entity: binary_sensor.door, name: Door, states: { "on": Open, "off": Closed } }
pages:
  - path: a
    title: A
    quick_actions: [bridge]
    columns:
      - - type: cells
          items:
            - { entity: binary_sensor.door, name: Door, states: { "on": Open, "off": Closed } }
            - { entity: sensor.uplink, name: Uplink, unit: " Mb/s", float_precision: 0 }
        - type: readouts
          items:
            - { entity: binary_sensor.motion, name: Motion, preset: motion }
            - { entity: sensor.uplink, name: Uplink, unit: " Mb/s", float_precision: 0 }
        - type: cascade
          items:
            - { entity: binary_sensor.door, preset: opened }
`

// State words are sent in their own case, as screen readers read words,
// and marked for the stylesheet to draw in capitals; a number keeps its
// unit's case.
func TestStateWordsInTheirOwnCase(t *testing.T) {
	srv := themeServer(t, "", wordsSite)
	for _, id := range []string{"binary_sensor.door", "binary_sensor.motion", "light.bridge"} {
		srv.src.CallService(strings.Split(id, ".")[0], "turn_on", nil, map[string]any{"entity_id": id})
	}
	body := get(t, srv.Handler(), "/t/a", nil)
	mustContain(t, body,
		`<span class="val val-word">Open</span>`,                                         // a cell's word
		`<span class="ro-value ro-word" style="color:var(--active-color)">Motion</span>`, // a readout's
		`<div class="cg-1 val-word"`,                                                     // the cascade's
		`Door &middot; Open</div>`,                                                       // an entity button's
		`aria-pressed="true">Bridge &middot; On</button>`)                                // a control's
	if regexp.MustCompile(`class="val val-word">\d`).MatchString(body) || !regexp.MustCompile(`class="val">\d+ Mb/s<`).MatchString(body) {
		t.Error("a number with its unit is marked as a word, or isn't shown as written")
	}
	if !regexp.MustCompile(`class="ro-value">\d+</span>`).MatchString(body) {
		t.Error("a readout's number is marked as a word")
	}
	for _, caps := range []string{">ON<", "&middot; ON<", ">OPEN<", ">MOTION<", ">UNAVAILABLE<"} {
		if strings.Contains(body, caps) {
			t.Errorf("%s is sent in capitals", caps)
		}
	}

}

// The weather section's words, its condition and NO ALERTS, are sent in
// their own case.
func TestWeatherWordsInTheirOwnCase(t *testing.T) {
	srv := weatherServer(t)
	srv.src.CallService("input_boolean", "turn_off", nil, map[string]any{"entity_id": "input_boolean.demo_alert"})
	page := get(t, srv.Handler(), "/t/w", nil)
	mustContain(t, page, `<span class="wx-alert-word">No alerts</span>`)
	m := regexp.MustCompile(`class="wx-word">([^<]+)<`).FindStringSubmatch(page)
	if m == nil || m[1] == strings.ToUpper(m[1]) {
		t.Errorf("condition word: %v", m)
	}
}

// A rangeBar's state words are drawn in capitals in the chart's SVG, which
// sizes its labels by their text.
func TestChartWords(t *testing.T) {
	got := chartWords(map[string]string{"on": "Open", "off": "Closed"})
	if got["on"] != "OPEN" || got["off"] != "CLOSED" {
		t.Errorf("chart words: %v", got)
	}
}

// A chart's series names are drawn in capitals, its legend's and its
// labels', written so in its SVG; the units on its axes keep their case.
func TestChartNamesInCapitals(t *testing.T) {
	if got := chartName(chart.Series{Entity: "sensor.demo_power", Label: "Grid"}, ha.State{}); got != "GRID" {
		t.Errorf("a label: %q", got)
	}
	st := ha.State{Attributes: map[string]any{"friendly_name": "Demo power"}}
	if got := chartName(chart.Series{Entity: "sensor.demo_power"}, st); got != "DEMO POWER" {
		t.Errorf("a friendly name: %q", got)
	}
	srv := exampleServer(t)
	svg := get(t, srv.Handler(), "/ex/_/cells/history-chart1?w=640&h=240", nil)
	mustContain(t, svg, ">GRID<", ">LOAD<", " kW<")
	if strings.Contains(svg, ">Grid<") || strings.Contains(svg, " KW<") {
		t.Errorf("a legend in its written case, or a unit in capitals: %s", svg)
	}
}

// The stylesheet draws state words and the alert symbol's texts in
// capitals.
func TestStateWordsDrawnInCapitals(t *testing.T) {
	css, err := os.ReadFile("../render/static/components.compat.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []*regexp.Regexp{
		regexp.MustCompile(`\.val-word, \.ro-word \{ text-transform: uppercase; \}`),
		regexp.MustCompile(`\.alert-text \{[^}]*text-transform: uppercase;`),
	} {
		if !rule.Match(css) {
			t.Errorf("no rule %s", rule)
		}
	}
}
