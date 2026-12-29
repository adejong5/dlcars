package site

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/view"
)

// An older setting name is refused, naming the setting it is now.
func TestOlderSettings(t *testing.T) {
	_, err := Parse("site.yaml", []byte(`
presets:
  hot: { alert_at: 90, decimals: 1 }
controls:
  door: { label: Door, entity: lock.door, on: unlock, inactive_states: [locked] }
panels:
  - buttons:
      - { page: a, label: Home }
pages:
  - path: a
    title: A
    columns:
      - - kind: cells
          items:
            - { entity: binary_sensor.door, label: Door, alert_states: [on], alert_below: 2 }
        - type: meters
          items:
            - { entity: sensor.x, max: 100, segments: 8, stops: [ice, gold, mars] }
`))
	var errs *Errors
	if !errors.As(err, &errs) {
		t.Fatalf("loaded: %v", err)
	}
	want := []string{ // by line
		"decimals is float_precision",
		"alert_at is animations, LCARdS's, which leave the colors alone: animations: [{ trigger: on_entity_change, preset: blink, while: { at_least: 90 } }]",
		"label is name",
		"on is tap_action",
		"inactive_states is state_classification",
		"label is name",
		"page is tap_action, as in Home Assistant and LCARdS: tap_action: { action: navigate, navigation_path: /a }",
		"kind is type",
		"label is name",
		"alert_states is animations, LCARdS's, which leave the colors alone: animations: [{ trigger: on_entity_change, preset: blink, while: { state: \"on\" } }]",
		"alert_below is animations, LCARdS's, which leave the colors alone: animations: [{ trigger: on_entity_change, preset: blink, while: { below: 2 } }]",
		"number of segments is segment_count",
		"stops is segments",
	}
	if len(errs.Problems) != len(want) {
		t.Fatalf("problems:\n%v", errs)
	}
	for i, w := range want {
		if !strings.Contains(errs.Problems[i].Msg, w) {
			t.Errorf("problem %d = %q, want %q", i, errs.Problems[i].Msg, w)
		}
	}
}

// A card copied from LCARdS or Home Assistant keeps its type, and its layout
// settings are set aside with a warning.
func TestCopiedCards(t *testing.T) {
	s, err := Parse("site.yaml", []byte(`
pages:
  - path: a
    title: A
    columns:
      - - type: custom:lcards-chart
          grid_options: { columns: 6, rows: 3 }
          sources: [{ entity: sensor.x }]
        - type: custom:lcards-slider
          entity: light.a
          card_mod: { style: "ha-card { color: red }" }
          view_layout: { grid-area: a }
`))
	if err != nil {
		t.Fatal(err)
	}
	col := s.Pages[0].Cols[0]
	if col[0].Kind != KindChart || col[0].Chart == nil || col[1].Kind != KindSlider || col[1].Slider == nil {
		t.Errorf("sections = %+v", col)
	}
	if len(s.Warnings) != 3 {
		t.Fatalf("warnings: %v", s.Warnings)
	}
	for i, k := range []string{"grid_options", "card_mod", "view_layout"} {
		if !strings.HasPrefix(s.Warnings[i].Msg, k+" is Home Assistant's") {
			t.Errorf("warning %d = %q", i, s.Warnings[i].Msg)
		}
	}
	if _, err := Parse("site.yaml", []byte("pages:\n  - path: a\n    title: A\n    columns:\n      - - { type: custom:lcards-button }\n")); err == nil ||
		!strings.Contains(err.Error(), "draws LCARdS's chart and slider cards") {
		t.Errorf("another LCARdS card: %v", err)
	}
}

func TestAlertKeys(t *testing.T) {
	for _, tc := range []struct {
		key     string
		yes, no []string
	}{
		{"on", []string{"on", " on "}, []string{"off", "On"}},
		{"above:10", []string{"10.5"}, []string{"10", "x", "unavailable"}},
		{"below:-2", []string{"-3"}, []string{"-2"}},
		{"at_least:10", []string{"10"}, []string{"9.9"}},
		{"at_most:10", []string{"10"}, []string{"10.1"}},
		{"between:-5:5", []string{"-5", "0", "5"}, []string{"5.1"}},
		{"between_exclusive:0:5", []string{"1"}, []string{"0", "5"}},
		{"zero", []string{"0", "0.0"}, []string{"1", "off"}},
		{"non_zero", []string{"2"}, []string{"0", "off"}},
		{"active", []string{"on", "open", "locked", "heat"}, []string{"off", "unlocked", "unknown"}},
		{"inactive", []string{"off", "closed", "unlocked"}, []string{"on", "unavailable"}},
		{"unavailable", []string{"unavailable", "unknown", ""}, []string{"off"}},
	} {
		test, err := stateKey(tc.key)
		if err != nil {
			t.Fatalf("%s: %v", tc.key, err)
		}
		for _, s := range tc.yes {
			if !test(s) {
				t.Errorf("%s should match %q", tc.key, s)
			}
		}
		for _, s := range tc.no {
			if test(s) {
				t.Errorf("%s shouldn't match %q", tc.key, s)
			}
		}
	}
	for _, bad := range []string{"above:x", "between:1", "between:a:2", "default"} {
		if _, err := stateKey(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestSegments(t *testing.T) {
	s := mustParse(t, `
pages:
  - path: a
    title: A
    columns:
      - - type: readouts
          items:
            - entity: sensor.x
              max: 100
              segments:
                - { from: 85, color: red }
                - { from: 0, color: "var(--lcars-green)" }
                - { from: 45, color: "#ffcc00" }
`)
	ro := s.Pages[0].Cols[0][0].Elems[0].Readout
	want := []view.ColorStep{{From: 0, Color: "#33cc99"}, {From: 45, Color: "#ffcc00"}, {From: 85, Color: "var(--red)"}}
	if !reflect.DeepEqual(ro.Colors, want) {
		t.Errorf("segments = %+v, want %+v (in order of from)", ro.Colors, want)
	}
	for _, tc := range []struct{ yaml, want string }{
		{"{ color: red }", "needs from"},
		{"{ from: 1 }", "needs a color"},
		{"{ from: 1, color: red, label: Hot }", "show the value, not a segment's label"},
	} {
		_, err := Parse("site.yaml", []byte("pages:\n  - path: a\n    title: A\n    columns:\n      - - type: meters\n          items:\n            - { entity: sensor.x, max: 1, segments: ["+tc.yaml+"] }\n"))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.yaml, err, tc.want)
		}
	}
}

func TestColors(t *testing.T) {
	for in, want := range map[string]string{
		"gold":                    "var(--gold)",
		"#ff9966":                 "#ff9966",
		"DarkOrange":              "darkorange",
		"transparent":             "transparent",
		"rgba(255, 153, 0, 0.5)":  "rgba(255, 153, 0, 0.5)",
		"hsl(36, 100%, 50%)":      "hsl(36, 100%, 50%)",
		"var(--level-high)":       "var(--level-high)",
		"var(--lcars-orange)":     "#ff7700",
		"var(--lcards-orange)":    "#ff6753",
		"var(--lcards-gray-dark)": "#2f3749",
		// a role follows an HA-LCARS theme, and has LCARS Default's otherwise
		"var(--lcars-ui-primary)": "var(--lcars-ui-primary, #ffbbaa)",
		// LCARdS's advice: HA-LCARS's color, falling back to LCARdS's
		"var(--lcars-ui-tertiary, var(--lcards-orange))": "var(--lcars-ui-tertiary, #ff6753)",
		"var(--my-color, gold)":                          "var(--my-color, var(--gold))",
	} {
		got, err := resolveColor(in)
		if err != nil || got != want {
			t.Errorf("%s = %q, %v; want %q", in, got, err, want)
		}
	}
	for in, want := range map[string]string{
		"hsl(36 100% 50%)":                 "write it with commas",
		"var(--lcards-ornge)":              `did you mean "orange"`,
		"var(--lcars-oragne)":              `did you mean "--lcars-orange"`,
		"alpha(var(--lcards-orange), 0.5)": "works out alpha() in the browser",
		"theme:colors.ui.primary":          "needs LCARdS running in the browser",
		"goldd":                            "use a palette name",
	} {
		if _, err := resolveColor(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", in, err, want)
		}
	}
}

func TestControlProblems(t *testing.T) {
	for _, tc := range []struct{ name, ctl, want string }{
		{"no name", "{ entity: light.a }", `needs a name`},
		{"navigate", "{ name: A, entity: light.a, tap_action: { action: navigate, navigation_path: /a } }", "a page link is a panel button"},
		{"more-info", "{ name: A, entity: light.a, tap_action: { action: more-info } }", "more-info dialog"},
		{"misspelled", "{ name: A, entity: light.a, tap_action: { action: toggel } }", `did you mean "toggle"`},
		{"no action", "{ name: A, entity: light.a, tap_action: { perform_action: light.turn_on } }", "needs an action"},
		{"no perform_action", "{ name: A, entity: light.a, tap_action: { action: perform-action } }", "needs perform_action"},
		{"data on toggle", "{ name: A, entity: light.a, tap_action: { action: toggle, data: { x: 1 } } }", "data is for a perform-action"},
		{"confirmation on none", "{ name: A, entity: light.a, tap_action: { action: none, confirmation: true } }", "an action of none does nothing to ask about"},
		{"confirmation word", "{ name: A, entity: light.a, tap_action: { action: toggle, confirmation: yes please } }", "true, false, or { text, exemptions }"},
		{"confirmation key", "{ name: A, entity: light.a, tap_action: { action: toggle, confirmation: { question: x } } }", `unknown setting "question" in confirmation`},
		{"confirmation empty text", "{ name: A, entity: light.a, tap_action: { action: toggle, confirmation: { text: \"\" } } }", "confirmation text: the question"},
		{"exemption user", "{ name: A, entity: light.a, tap_action: { action: toggle, confirmation: { exemptions: [{ user: \"\" }] } } }", "exemption needs a user"},
		{"exemption key", "{ name: A, entity: light.a, tap_action: { action: toggle, confirmation: { exemptions: [{ name: Captain }] } } }", `unknown setting "name" in a confirmation's exemption`},
		{"no exemptions", "{ name: A, entity: light.a, tap_action: { action: toggle, confirmation: { exemptions: [] } } }", "a list of { user"},
		{"hold", "{ name: A, entity: light.a, hold_action: { action: toggle } }", "acts on a tap"},
		{"group", "{ name: A, entity: light.a, state_classification: { ready: [x] } }", "a group of your own"},
		{"else default", "{ name: A, entity: light.a, state_classification: { else: default } }", "active or inactive"},
	} {
		_, err := Parse("site.yaml", []byte("controls:\n  a: "+tc.ctl+"\n"))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

// An item's alert is animations: one entry per state key, or the
// conditions when a key has no while of LCARdS's.
func TestAlertIsAnimations(t *testing.T) {
	for _, c := range []struct{ yaml, want string }{
		{`alert: [on, "between:2:5"]`, `animations: [{ trigger: on_entity_change, preset: blink, while: { state: "on" } }, { trigger: on_entity_change, preset: blink, while: { at_least: 2, at_most: 5 } }]`},
		{`alert: ["between_exclusive:2:5"]`, `while: { above: 2, below: 5 }`},
		{`alert: [active]`, `it has none for "active"`},
	} {
		_, err := Parse("test.yaml", []byte("pages:\n  - path: a\n    title: A\n    columns:\n      - - type: cells\n          items:\n            - { entity: binary_sensor.x, "+c.yaml+" }\n"))
		if err == nil || !strings.Contains(err.Error(), "alert is animations, LCARdS's") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.yaml, err)
		}
	}
}
