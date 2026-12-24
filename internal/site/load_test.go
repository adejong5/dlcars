package site

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/view"
)

func loadExample(t *testing.T) *Site {
	t.Helper()
	s, err := LoadFile("../../examples/site.yaml")
	if err != nil {
		t.Fatalf("example site: %v", err)
	}
	return s
}

func TestExampleSite(t *testing.T) {
	s := loadExample(t)
	if s.Label != "EXAMPLE" || len(s.Pages) != 5 {
		t.Fatalf("label %q, %d pages", s.Label, len(s.Pages))
	}
	ops := s.Pages[0]
	if ops.Banner != "EXAMPLE • OPERATIONS" {
		t.Errorf("default banner = %q", ops.Banner)
	}
	if ops.Screen != DefaultScreen {
		t.Errorf("default screen = %v", ops.Screen)
	}
	if got := s.Controls[0]; got.ID != "shields" || got.Domain != "switch" {
		t.Errorf("first control (file order, domain from entity) = %+v", got)
	}

	if got := ops.ColWidths; len(got) != 2 || got[0] != "300px" || got[1] != "" {
		t.Errorf("ops column widths = %q", got)
	}
	if len(s.Warnings) != 0 {
		t.Errorf("the example's columns wrap: %+v", s.Warnings)
	}

	light := ops.Cols[1][0]
	if light.Kind != KindControls || light.Color != "var(--gold)" || light.PillCols != 3 || len(light.Groups) != 2 {
		t.Errorf("lighting bezel = %+v", light)
	}

	deck := s.Pages[1].Cols[0][0].Elems[0]
	want := view.MeterSpec{Label: "Deck 1", Min: 50, Max: 90, Unit: "°F", Decimals: 1, Segments: 16, Colors: view.EvenColors(LevelStops, 50, 90)}
	if deck.Kind != ElemMeter || !reflect.DeepEqual(deck.Meter, want) {
		t.Errorf("room_temp_f meter = %+v", deck.Meter)
	}
	// percent on a readout: segments (meter-only) is ignored, not an error
	if ro := s.Pages[1].Cols[1][0].Elems[1].Readout; ro.Max != 100 || ro.Unit != "%" {
		t.Errorf("percent readout = %+v", ro)
	}
	if bar := s.Pages[1].Cols[1][1].Elems[0].Bar; bar.Color != "var(--ice)" || bar.Max != 100 {
		t.Errorf("battery bar = %+v", bar)
	}
}

func TestScreen(t *testing.T) {
	s, err := Parse("site.yaml", []byte("pages:\n  - path: a\n    title: A\n    screen: 1280x800\n    columns:\n      - - type: cells\n          items: [{ entity: sensor.x }]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Pages[0].Screen; got != (Screen{1280, 800}) || got.String() != "1280x800" {
		t.Errorf("screen = %v", got)
	}
}

func TestControls(t *testing.T) {
	s := loadExample(t)
	ctl := map[string]Control{}
	for _, c := range s.Controls {
		ctl[c.ID] = c
	}
	press := func(c Control, state string) Call {
		t.Helper()
		call, ok := c.Pressed(state)
		if !ok {
			t.Fatalf("%s: pressing in %q does nothing", c.ID, state)
		}
		return call
	}

	// A switch toggles, lit for LCARdS's active states.
	sw := ctl["shields"]
	if c := press(sw, "off"); c.Domain != "switch" || c.Service != "turn_on" || !c.On || c.Target["entity_id"] != "switch.shields" {
		t.Errorf("switch off pressed: %+v", c)
	}
	if c := press(sw, "on"); c.Service != "turn_off" || c.On {
		t.Errorf("switch on pressed: %+v", c)
	}

	// A lock toggles as Home Assistant's does; state_classification lights
	// it while it's open.
	lock := ctl["airlock"]
	if c := press(lock, "locked"); c.Domain != "lock" || c.Service != "unlock" || !c.On {
		t.Errorf("locked airlock pressed: %+v", c)
	}
	if c := press(lock, "unlocked"); c.Service != "lock" || c.On {
		t.Errorf("unlocked airlock pressed: %+v", c)
	}
	if c := press(lock, "unknown"); c.Service != "lock" {
		t.Errorf("unknown airlock pressed: %+v (Home Assistant locks it)", c)
	}
	if lock.Active("locked") || !lock.Active("unlocked") || !lock.Active("jammed") || lock.Active("unavailable") {
		t.Error("state_classification { inactive: [locked], else: active }")
	}

	// A perform-action calls its action whatever the state.
	st := ctl["stations"]
	for _, state := range []string{"on", "off"} {
		c := press(st, state)
		if c.Domain != "script" || c.Service != "turn_on" || !reflect.DeepEqual(c.Target, map[string]any{"entity_id": []string{"script.battle_stations"}}) {
			t.Errorf("perform-action pressed in %s: %+v", state, c)
		}
		if c.On != (state == "on") {
			t.Errorf("perform-action in %s shows on = %v; it should stay as it is", state, c.On)
		}
	}
}

func TestToggleServices(t *testing.T) {
	for _, tc := range []struct{ entity, state, domain, service string }{
		{"light.a", "off", "light", "turn_on"},
		{"light.a", "on", "light", "turn_off"},
		{"climate.a", "heat", "climate", "turn_off"},
		{"cover.a", "closed", "cover", "open_cover"},
		{"cover.a", "open", "cover", "close_cover"},
		{"valve.a", "closed", "valve", "open_valve"},
		{"lock.a", "locked", "lock", "unlock"},
		{"button.a", "unknown", "button", "press"},
		{"input_button.a", "2026-01-01", "input_button", "press"},
		{"scene.a", "unknown", "scene", "turn_on"},
		{"group.a", "on", "homeassistant", "turn_off"},
	} {
		s := mustParse(t, "controls:\n  a: { name: A, entity: "+tc.entity+" }\n")
		c, _ := s.Controls[0].Pressed(tc.state)
		if c.Domain != tc.domain || c.Service != tc.service {
			t.Errorf("%s in %s: %s.%s, want %s.%s", tc.entity, tc.state, c.Domain, c.Service, tc.domain, tc.service)
		}
	}
}

func TestControlActions(t *testing.T) {
	s := mustParse(t, `
controls:
  scene: { name: Scene, entity: light.a, tap_action: { action: perform-action, perform_action: scene.turn_on, data: { transition: 2 }, target: { entity_id: scene.evening } } }
  show:  { name: Show, entity: sensor.a, tap_action: { action: none } }
  lit:   { name: Lit, entity: input_select.mode, state_classification: { active: [alpha] } }
`)
	c, _ := s.Controls[0].Pressed("on")
	if c.Domain != "scene" || c.Service != "turn_on" || c.Data["transition"] != 2 || !reflect.DeepEqual(c.Target["entity_id"], []string{"scene.evening"}) {
		t.Errorf("perform-action: %+v", c)
	}
	if _, ok := s.Controls[1].Pressed("12"); ok {
		t.Error("action none should do nothing")
	}
	lit := s.Controls[2]
	if !lit.Active("alpha") || lit.Active("beta") || !lit.Active("on") {
		t.Error("state_classification active adds to LCARdS's active states")
	}
}

func TestTileFormatting(t *testing.T) {
	s := loadExample(t)
	airlock := s.Pages[0].Cols[0][0].Elems[1].Tile
	if airlock.Format("on") != "OPEN" || anim(airlock, "on") != "anim-blink" || anim(airlock, "off") != "" {
		t.Error("opened + blink_on presets not applied")
	}
	grid := s.Pages[0].Cols[0][0].Elems[0].Tile
	if grid.Format("12.345") != "12.3" {
		t.Errorf("float_precision: %q", grid.Format("12.345"))
	}
	core := s.Pages[2].Cols[0][0].Elems[1].Tile
	if core.Label != "" || anim(core, "170") != "anim-blink" || anim(core, "150") != "" {
		t.Error("cascade tile: site preset hot_core not applied")
	}
}

// anim is the animation classes a tile's value has at raw.
func anim(sp view.TileSpec, raw string) string { return view.RenderTile(sp, raw, true).Anim }

func TestStatesAndDecimalsTogether(t *testing.T) {
	s := mustParse(t, `
pages:
  - path: a
    title: A
    columns:
      - - type: cells
          items:
            - { entity: sensor.x, float_precision: 1, states: { unavailable: OFFLINE } }
`)
	f := s.Pages[0].Cols[0][0].Elems[0].Tile.Format
	if f("unavailable") != "OFFLINE" || f("2.25") != "2.2" && f("2.25") != "2.3" {
		t.Errorf("combined formatter: %q %q", f("unavailable"), f("2.25"))
	}
}

// Unquoted on/off are plain strings (YAML 1.2), as Home Assistant users write.
func TestUnquotedOnOff(t *testing.T) {
	s := mustParse(t, `
pages:
  - path: a
    title: A
    columns:
      - - type: cells
          items:
            - { entity: binary_sensor.x, states: { on: YES, off: NO }, animations: [{ trigger: on_entity_change, preset: blink, while: { state: on } }] }
`)
	tile := s.Pages[0].Cols[0][0].Elems[0].Tile
	if got := tile.Format("on"); got != "YES" {
		t.Errorf("states on = %q", got)
	}
	if anim(tile, "on") != "anim-blink" || anim(tile, "off") != "" {
		t.Error("while: { state: on }")
	}
}

func TestEmptyFile(t *testing.T) {
	s := mustParse(t, "# nothing yet\n")
	if len(s.Pages) != 0 || s.Label != "LCARS" {
		t.Errorf("empty site = %+v", s)
	}
}

func mustParse(t *testing.T, src string) *Site {
	t.Helper()
	s, err := Parse("test.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const page = `
pages:
  - path: a
    title: A
    columns:
      - - type: cells
          items:
            - { entity: sensor.x }
`

// TestProblems: each mistake is reported at its line with a usable message.
func TestProblems(t *testing.T) {
	cases := []struct {
		name, src, want string
		line            int
	}{
		{"unknown setting with suggestion", "title: X\npages:\n  - path: a\n    titel: A\n", `unknown setting "titel" in a page (did you mean "title"?)`, 4},
		{"unknown kind", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: tiles\n          items: [{ entity: sensor.x }]\n", `section type "tiles"`, 5},
		{"undefined control", "controls:\n  hvac: { name: H, entity: climate.h }\npages:\n  - path: a\n    title: A\n    quick_actions: [hvc]\n    columns:\n      - - type: cells\n          items: [{ entity: sensor.x }]\n", `quick action "hvc" is not a control defined under controls (did you mean "hvac"?)`, 6},
		{"unknown preset", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: meters\n          items:\n            - { entity: sensor.x, preset: room_temp }\n", `unknown preset "room_temp"`, 7},
		{"setting not for kind", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: bars\n          items:\n            - { entity: sensor.x, max: 10, segment_count: 8 }\n", `"segment_count" does not apply to a bars item`, 7},
		{"meter needs max", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: meters\n          items:\n            - { entity: sensor.x }\n", "needs max", 7},
		{"bad entity", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: cells\n          items:\n            - { entity: Sensor X }\n", "needs an entity id", 7},
		{"reserved slug", strings.Replace(page, "path: a", "path: healthz", 1), `"healthz" is reserved`, 3},
		{"bad screen", strings.Replace(page, "title: A", "title: A\n    screen: 1280*800", 1), `screen "1280*800": give the width and height`, 5},
		{"screen too small", strings.Replace(page, "title: A", "title: A\n    screen: 200x100", 1), "from 320x240 to 7680x4320", 5},
		{"duplicate slug", page + "  - path: a\n    title: B\n    columns:\n      - - type: cells\n          items: [{ entity: sensor.y }]\n", `"a" is used twice`, 9},
		{"duplicate control", "controls:\n  a: { name: A, entity: light.a }\n  a: { name: B, entity: light.b }\n", `"a" is defined twice (first at line 2)`, 3},
		{"bad color", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: controls\n          color: goldd\n          groups: [[x]]\ncontrols:\n  x: { name: X, entity: light.x }\n", `color "goldd"`, 6},
		{"pill columns", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: cells\n          columns: 4\n          items: [{ entity: sensor.x }]\n", "columns must be 1, 2 or 3", 6},
		{"renamed site", "site: X\n", `unknown setting "site": the installation's name is its title`, 1},
		{"renamed slug", "pages:\n  - slug: a\n    title: A\n", `unknown setting "slug": a page's address is its path`, 2},
		{"renamed page controls", "pages:\n  - path: a\n    title: A\n    controls: [x]\n", `unknown setting "controls": the buttons under the banner are quick_actions`, 4},
		{"renamed pill_cols", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: cells\n          pill_cols: 3\n          items: [{ entity: sensor.x }]\n", `unknown setting "pill_cols": the pill grid is columns`, 6},
		{"renamed fit", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: picture\n          image: a.svg\n          fit: cover\n", `unknown setting "fit": write fit_mode`, 7},
		{"older service", "controls:\n  a: { name: A, entity: light.a, tap_action: { action: perform-action, service: light.turn_on } }\n", `unknown setting "service": write perform_action`, 2},
		{"older service_data", "controls:\n  a: { name: A, entity: light.a, tap_action: { action: perform-action, perform_action: light.turn_on, service_data: {} } }\n", `unknown setting "service_data": write data`, 2},
		{"older call-service", "controls:\n  a: { name: A, entity: light.a, tap_action: { action: call-service, perform_action: light.turn_on } }\n", `tap_action call-service: Home Assistant's older name for perform-action`, 2},
		{"wrong type", "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: bars\n          items:\n            - { entity: sensor.x, max: lots }\n", "into a number", 7},
		{"include", "pages: !include pages.yaml\n", "!include is not available yet", 1},
		{"older state list", "controls:\n  a: { name: A, entity: lock.a, active_states: [x] }\n", "active_states is state_classification", 2},
		{"builtin preset name", "presets:\n  motion: { float_precision: 1 }\n", "already a built-in preset", 2},
		{"overlay dismiss mode", "alert_overlay:\n  dismiss_mode: tap\n", `dismiss_mode "tap": use dismiss, reset, auto-dismiss or auto-reset`, 2},
		{"overlay layers", "alert_overlay:\n  layers: { backdrop: { preset: blur } }\n", "LCARdS's screen effects need a browser running LCARdS", 2},
		{"overlay condition", "alert_overlay:\n  conditions:\n    green_alert: { display: band }\n", `condition "green_alert"`, 3},
		{"overlay band", "alert_overlay:\n  band: { position: middle }\n", `band position "middle"`, 2},
		{"overlay band dashes", "alert_overlay:\n  band: { dash_width: 4 }\n", "they take position, height and emblem", 2},
		{"overlay template", "alert_overlay:\n  alert_button: { text: { sub_text: { content: \"{variables.deck}\" } } }\n", "sub_text: {variables.deck}: there are no variables here", 2},
		{"overlay seconds", "alert_overlay:\n  auto_dismiss_seconds: 0.5\n", "a whole number of seconds", 2},
		{"overlay true", "alert_overlay: true\n", "alert_overlay: false turns the overlay off", 1},
		{"too many pages", "pages:\n" + strings.Repeat("  - { path: p, title: P, screen: 800x480, columns: [[{ type: cells, items: [{ entity: sensor.x }] }]] }\n", 7), `too many pages: the sidebar has a block for each, and page "p"'s 800x480 screen holds 6`, 8},
	}
	for _, c := range cases {
		_, err := Parse("test.yaml", []byte(c.src))
		var errs *Errors
		if !errors.As(err, &errs) {
			t.Errorf("%s: err = %v, want *Errors", c.name, err)
			continue
		}
		found := false
		for _, p := range errs.Problems {
			if strings.Contains(p.Msg, c.want) {
				found = true
				if p.Line != c.line {
					t.Errorf("%s: at line %d, want %d (%s)", c.name, p.Line, c.line, p.Msg)
				}
			}
		}
		if !found {
			t.Errorf("%s: no problem containing %q in:\n%v", c.name, c.want, err)
		}
	}
}

// TestProblemsAllReported: independent mistakes are listed together, so an
// agent can fix them in one pass.
func TestProblemsAllReported(t *testing.T) {
	src := `
pages:
  - path: a
    title: A
    quick_actions: [nope]
    columns:
      - - type: meters
          items:
            - { entity: sensor.x }
            - { entity: sensor.y, preset: missing }
`
	_, err := Parse("site.yaml", []byte(src))
	var errs *Errors
	if !errors.As(err, &errs) || len(errs.Problems) < 3 {
		t.Fatalf("want 3+ problems, got %v", err)
	}
	if !strings.HasPrefix(err.Error(), "site.yaml:5: ") {
		t.Errorf("message format: %s", err)
	}
}

func TestWatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "site.yaml")
	// Each version replaces the file whole, as editors that save by renaming
	// do: os.WriteFile truncates first, and the watcher could read the
	// empty file between.
	write := func(data string) {
		tmp := filepath.Join(dir, "site.yaml.tmp")
		if err := os.WriteFile(tmp, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(tmp, path); err != nil {
			t.Fatal(err)
		}
	}

	type call struct {
		pages int
		err   error
	}
	var mu sync.Mutex
	var calls []call
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Watch(ctx, path, 10*time.Millisecond, func(s *Site, err error) {
		mu.Lock()
		defer mu.Unlock()
		c := call{err: err}
		if s != nil {
			c.pages = len(s.Pages)
		}
		calls = append(calls, c)
	})
	waitFor := func(n int) call {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			mu.Lock()
			if len(calls) >= n {
				c := calls[n-1]
				mu.Unlock()
				return c
			}
			mu.Unlock()
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("watch: no call %d", n)
		return call{}
	}

	if c := waitFor(1); !errors.Is(c.err, fs.ErrNotExist) {
		t.Fatalf("missing file: %v", c.err)
	}
	write(page)
	if c := waitFor(2); c.err != nil || c.pages != 1 {
		t.Fatalf("created: %+v", c)
	}
	write("pages: [oops")
	if c := waitFor(3); c.err == nil {
		t.Fatal("broken file: no error")
	}
	write(page)
	if c := waitFor(4); c.err != nil || c.pages != 1 {
		t.Fatalf("fixed: %+v", c)
	}
	time.Sleep(50 * time.Millisecond) // unchanged content: no further calls
	mu.Lock()
	n := len(calls)
	mu.Unlock()
	if n != 4 {
		t.Fatalf("unchanged file reloaded: %d calls", n)
	}
}

func TestCheckEntities(t *testing.T) {
	s := mustParse(t, `
controls:
  hall: { name: Hall, entity: light.hall }
  door: { name: Door, entity: binary_sensor.door }
  gone: { name: Gone, entity: switch.gone }
pages:
  - path: a
    title: A
    columns:
      - - type: meters
          items:
            - { entity: sensor.kitchn_temp, max: 90 }
            - { entity: binary_sensor.door, max: 1 }
            - { entity: sensor.offline, max: 9 }
        - type: cells
          items:
            - { entity: binary_sensor.door }
`)
	states := map[string]string{
		"light.hall": "on", "binary_sensor.door": "off", "sensor.offline": "unavailable",
		"sensor.kitchen_temp": "71.2", "sensor.porch_temp": "60",
		"light.hallway": "on", "switch.hall_desk_fan": "on", "switch.hall_ceiling_fan": "off", "switch.hall_far": "off",
	}
	got := strings.Join(Format("site.yaml", "warning: ", CheckEntities(s, states)), "\n")
	for _, want := range []string{
		"site.yaml:4: warning: control door: binary_sensor.door can't be switched",
		"site.yaml:5: warning: control gone: entity switch.gone is not in Home Assistant",
		"site.yaml:12: warning: entity sensor.kitchn_temp is not in Home Assistant (did you mean sensor.kitchen_temp?)",
		`site.yaml:13: warning: a meters item shows a number, but binary_sensor.door is "off"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "offline") || strings.Contains(got, ":3:") || strings.Contains(got, ":17:") {
		t.Errorf("unexpected warning in:\n%s", got)
	}
}

func TestNearest(t *testing.T) {
	cands := []string{"switch.hall_desk_fan", "switch.hall_ceiling_fan", "switch.hall_far", "switch.fileserver_fan"}
	for _, tc := range []struct{ id, want string }{
		{"switch.hall_fan", "switch.hall_ceiling_fan switch.hall_desk_fan"}, // all words present: both, not hall_far
		{"switch.file_server_fan", "switch.fileserver_fan"},                 // renamed: closest spelling
		{"switch.garage", ""},
	} {
		if got := strings.Join(nearest(tc.id, cands), " "); got != tc.want {
			t.Errorf("nearest(%s) = %q, want %q", tc.id, got, tc.want)
		}
	}
}

// chartPage is a page holding one chart section, its settings and items
// indented to sit under "type: chart".
func chartPage(settings, sources string) string {
	return "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: chart\n" + settings + "          sources:\n" + sources
}

// A chart section is LCARdS's chart card: sources and a style.
func TestChartSection(t *testing.T) {
	src := chartPage(`          heading: Climate
          chart_type: area
          graph_span: 12h
          yaxis:
            - { min: 10, max: 30 }
          style:
            thresholds:
              - { value: 25, label: Warm }
              - { value: 15, color: blue, dash: true }
            legend: { show: true }
`, `            - entity: sensor.hall
              name: Hall
              unit: "°C"
              float_precision: 1
              color: gold
              curve: stepline
              group_by: { duration: 30min, func: max }
            - entity: sensor.energy
              type: column
              opacity: 0.4
              statistics: { type: change, period: day }
`)
	s, err := Parse("test.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	sec := s.Pages[0].Cols[0][0]
	sp := sec.Chart
	if sp == nil || sp.Type != "area" || sp.Span != 12*time.Hour || len(sp.Axes) != 1 || *sp.Axes[0].Min != 10 || *sp.Axes[0].Max != 30 || !*sp.Legend {
		t.Fatalf("spec %+v", sp)
	}
	if len(sp.Thresholds) != 2 || sp.Thresholds[0].Label != "Warm" || sp.Thresholds[1].Color != "var(--blue)" || !sp.Thresholds[1].Dash {
		t.Errorf("thresholds %+v", sp.Thresholds)
	}
	hall, energy := sp.Series[0], sp.Series[1]
	if hall.Label != "Hall" || hall.Color != "var(--gold)" || hall.Curve != "stepline" || *hall.Decimals != 1 ||
		hall.Group == nil || hall.Group.Duration != 30*time.Minute || hall.Group.Func != "max" || hall.Group.Fill != "last" {
		t.Errorf("hall %+v", hall)
	}
	if energy.Type != "column" || *energy.Opacity != 0.4 || energy.StrokeWidth != nil || energy.Curve != "" ||
		energy.Stats == nil || energy.Stats.Type != "change" || energy.Stats.Period != "day" {
		t.Errorf("energy %+v", energy)
	}
	if len(sec.Elems) != 2 || sec.Elems[0].Kind != ElemSeries || sec.Elems[1].Entity != "sensor.energy" {
		t.Errorf("elems %+v", sec.Elems)
	}

	// LCARdS's defaults: a 24-hour line chart, the rest left to LCARdS
	s, err = Parse("test.yaml", []byte(chartPage("", "            - entity: sensor.x\n")))
	if err != nil {
		t.Fatal(err)
	}
	if sp := s.Pages[0].Cols[0][0].Chart; sp.Type != "line" || sp.Span != 24*time.Hour || sp.Series[0].Opacity != nil || sp.Series[0].Curve != "" {
		t.Errorf("defaults %+v", sp)
	}

	// a preset's label and decimals are a source's name and float_precision
	src = "presets:\n  temp: { name: Preset, float_precision: 2, unit: \"°C\" }\n" +
		chartPage("", "            - { entity: sensor.a, preset: temp }\n            - { entity: sensor.b, preset: temp, name: Own, float_precision: 0 }\n")
	if s, err = Parse("test.yaml", []byte(src)); err != nil {
		t.Fatal(err)
	}
	a, b := s.Pages[0].Cols[0][0].Chart.Series[0], s.Pages[0].Cols[0][0].Chart.Series[1]
	if a.Label != "Preset" || *a.Decimals != 2 || a.Unit != "°C" || b.Label != "Own" || *b.Decimals != 0 {
		t.Errorf("presets %+v %+v", a, b)
	}
}

// Radial bars and gauges take style.gauge; radars style.radar; pies take
// defaults.
func TestValueCharts(t *testing.T) {
	src := chartPage(`          chart_type: radialBar
          style:
            gauge: { start_angle: -135, end_angle: 135, max: 40, hollow: 40, total: true, percent: true }
`, "            - entity: sensor.t\n            - { entity: sensor.b, statistics: { type: change, period: day } }\n")
	s, err := Parse("test.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	sp := s.Pages[0].Cols[0][0].Chart
	if sp.Type != "radialBar" || sp.GaugeStart != -135 || sp.GaugeEnd != 135 || sp.GaugeHollow != 40 || !sp.GaugeTotal || !sp.GaugePercent {
		t.Fatalf("spec %+v", sp)
	}
	if lo, hi := chart.GaugeRange(*sp); lo != 0 || hi != 40 || sp.Series[1].Stats == nil {
		t.Errorf("range %g–%g, %+v", lo, hi, sp.Series[1])
	}
	s, err = Parse("test.yaml", []byte(chartPage("          chart_type: radialBar\n", "            - entity: sensor.t\n")))
	if err != nil {
		t.Fatal(err)
	}
	if sp := s.Pages[0].Cols[0][0].Chart; sp.GaugeStart != -90 || sp.GaugeEnd != 90 || sp.GaugeHollow != 65 || sp.GaugeTotal || sp.GaugePercent {
		t.Errorf("radialBar defaults %+v", sp)
	}
	s, err = Parse("test.yaml", []byte(chartPage("          chart_type: gauge\n          style:\n            gauge: { min: -20, max: 50 }\n", "            - entity: sensor.t\n")))
	if err != nil {
		t.Fatal(err)
	}
	if sp := s.Pages[0].Cols[0][0].Chart; sp.GaugeStart != -135 || sp.GaugeEnd != 135 || *sp.GaugeMin != -20 || *sp.GaugeMax != 50 {
		t.Errorf("gauge %+v", sp)
	}
	s, err = Parse("test.yaml", []byte(chartPage("          chart_type: radar\n          style:\n            radar: { max: 10 }\n", "            - entity: sensor.t\n            - entity: sensor.u\n")))
	if err != nil {
		t.Fatal(err)
	}
	if sp := s.Pages[0].Cols[0][0].Chart; sp.RadarMin != nil || *sp.RadarMax != 10 {
		t.Errorf("radar %+v", sp)
	}
	if _, err := Parse("test.yaml", []byte(chartPage("          chart_type: donut\n          graph_span: 1d\n", "            - entity: sensor.a\n            - { entity: sensor.b, group_by: { duration: 1d, func: delta } }\n"))); err != nil {
		t.Errorf("donut: %v", err)
	}
}

// The chart types that take their own source settings, or a group_by
// function of their own.
func TestChartTypeSources(t *testing.T) {
	src := chartPage("          chart_type: sunburst\n", "            - { entity: sensor.a, path: [Deck 1, Bridge] }\n            - { entity: sensor.b, path: Kitchen }\n")
	s, err := Parse("test.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if p := s.Pages[0].Cols[0][0].Chart.Series; len(p[0].Path) != 2 || p[0].Path[1] != "Bridge" || p[1].Path[0] != "Kitchen" {
		t.Errorf("sunburst %+v", p)
	}
	src = chartPage("          chart_type: sankey\n", "            - { entity: sensor.solar, feeds: House }\n            - { entity: sensor.oven, part_of: Kitchen }\n")
	if s, err = Parse("test.yaml", []byte(src)); err != nil {
		t.Fatal(err)
	}
	if p := s.Pages[0].Cols[0][0].Chart.Series; p[0].Feeds != "House" || p[1].PartOf != "Kitchen" {
		t.Errorf("sankey %+v", p)
	}
	for typ, fn := range chart.ArrayFuncs {
		src := chartPage("          chart_type: "+typ+"\n", "            - { entity: sensor.a, group_by: { duration: 1h, func: "+fn+" } }\n")
		if _, err := Parse("test.yaml", []byte(src)); err != nil {
			t.Errorf("%s: %v", typ, err)
		}
	}
	if _, err := Parse("test.yaml", []byte(chartPage("          chart_type: rangeArea\n", "            - { entity: sensor.a, statistics: {} }\n"))); err != nil {
		t.Errorf("rangeArea statistics: %v", err)
	}
}

func TestChartAxesBandsHeight(t *testing.T) {
	src := chartPage(`          height: 200
          yaxis:
            - id: temperature
            - { id: humidity, opposite: true, min: 0, max: 100, decimals: 0 }
          state_bands:
            - entity: climate.hall
              attribute: hvac_action
              states: [heating, cooling]
              min_duration: 10min
              color: { heating: orange, default: "#123456" }
              label: true
            - { entity: binary_sensor.window }
`, "            - entity: sensor.t\n            - { entity: sensor.h, yaxis_id: humidity }\n")
	s, err := Parse("test.yaml", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	sp := s.Pages[0].Cols[0][0].Chart
	if sp.Height != "200px" || len(sp.Axes) != 2 || sp.Axes[0].ID != "temperature" || !sp.Axes[1].Opposite || *sp.Axes[1].Max != 100 || *sp.Axes[1].Decimals != 0 {
		t.Fatalf("spec %+v", sp)
	}
	if sp.Series[0].Axis != 0 || sp.Series[1].Axis != 1 {
		t.Errorf("series axes %d %d", sp.Series[0].Axis, sp.Series[1].Axis)
	}
	hall, window := sp.Bands[0], sp.Bands[1]
	if hall.Attribute != "hvac_action" || len(hall.States) != 2 || hall.MinDuration != 10*time.Minute || !hall.Label ||
		hall.Colors["heating"] != "var(--orange)" || hall.Colors["default"] != "#123456" || hall.Opacity != nil {
		t.Errorf("hall band %+v", hall)
	}
	if len(window.States) != 0 || window.Line == 0 {
		t.Errorf("window band %+v", window)
	}
	for _, h := range []string{"12rem", "40vh", "180px"} {
		s, err := Parse("test.yaml", []byte(chartPage("          height: "+h+"\n", "            - entity: sensor.x\n")))
		if err != nil || s.Pages[0].Cols[0][0].Chart.Height != h {
			t.Errorf("height %s: %v", h, err)
		}
	}
}

func TestChartProblems(t *testing.T) {
	x := "            - entity: sensor.x\n"
	cases := []struct {
		name, settings, sources, want string
		line                          int
	}{
		{"chart_type", "          chart_type: rader\n", x, `chart_type "rader": use one of line, area`, 6},
		{"3D chart", "          chart_type: bar3D\n", x, `chart_type "bar3D": LCARdS's 3D charts need WebGL`, 6},
		{"graph_span", "          graph_span: forever\n", x, "graph_span: duration", 6},
		{"min above max", "          yaxis:\n            - { min: 5, max: 1 }\n", x, "max must be greater than min", 7},
		{"style key", "          style:\n            legend_show: true\n", x, `unknown setting "legend_show" in a chart's style`, 7},
		{"threshold value", "          style:\n            thresholds:\n              - { label: X }\n", x, "a threshold needs a value", 8},
		{"threshold key", "          style:\n            thresholds:\n              - { value: 1, colour: red }\n", x, `unknown setting "colour" in a threshold (did you mean "color"?)`, 8},
		{"source label", "", "            - { entity: sensor.x, label: X }\n", `unknown setting "label": a source's label is its name`, 7},
		{"source decimals", "", "            - { entity: sensor.x, decimals: 1 }\n", "float_precision", 7},
		{"source key", "", "            - { entity: sensor.x, colour: red }\n", `unknown setting "colour" in a source (did you mean "color"?)`, 7},
		{"section min", "          min: 0\n", x, "yaxis: [{ min, max }]", 6},
		{"section thresholds", "          thresholds: []\n", x, "thresholds go under style", 6},
		{"timeline", "          chart_type: timeline\n", x, "LCARdS's timeline is rangeBar", 6},
		{"dial", "          chart_type: dial\n", x, "needle dial is gauge", 6},
		{"float_precision", "", "            - { entity: sensor.x, float_precision: 9 }\n", "float_precision must be 0–6", 7},
		{"no sources", "          items: [{ entity: sensor.x }]\n", "", "a chart lists sources", 6},
		{"curve", "", "            - { entity: sensor.x, curve: wavy }\n", `curve "wavy"`, 7},
		{"stats type", "", "            - { entity: sensor.x, statistics: { type: average } }\n", `statistics type "average"`, 7},
		{"stats key", "", "            - { entity: sensor.x, statistics: { kind: mean } }\n", `unknown setting "kind" in statistics`, 7},
		{"group duration", "", "            - { entity: sensor.x, group_by: { func: avg } }\n", "group_by needs a duration", 7},
		{"group func", "", "            - { entity: sensor.x, group_by: { duration: 1h, func: mean } }\n", `group_by func "mean"`, 7},
		{"stats and group", "", "            - { entity: sensor.x, statistics: {}, group_by: { duration: 1h } }\n", "not both", 7},
		{"too many buckets", "          graph_span: 1w\n", "            - { entity: sensor.x, group_by: { duration: 1min } }\n", "at most 1000 buckets", 8},
		{"opacity", "", "            - { entity: sensor.x, opacity: 2 }\n", "opacity must be 0–1", 7},
		{"rangeBar series", "          chart_type: rangeBar\n", "            - { entity: climate.x, statistics: {} }\n", "rangeBar chart draws each entity's states", 8},
		{"rangeBar axis", "          chart_type: rangeBar\n          yaxis:\n            - { max: 4 }\n", "            - entity: climate.x\n", "yaxis does not apply to a rangeBar chart", 7},
		{"rangeBar curve", "          chart_type: rangeBar\n", "            - { entity: climate.x, curve: straight }\n", "curve does not apply to a rangeBar chart", 8},
		{"states on a line", "", "            - { entity: sensor.x, states: { on: OPEN } }\n", "states applies to a rangeBar chart only", 7},
		{"path on a line", "", "            - { entity: sensor.x, path: [A] }\n", "path applies to a sunburst chart only", 7},
		{"feeds on a pie", "          chart_type: pie\n", "            - { entity: sensor.x, feeds: A }\n", "feeds does not apply to a pie chart", 8},
		{"feeds and part_of", "          chart_type: sankey\n", "            - { entity: sensor.x, feeds: A, part_of: B }\n", "not both", 8},
		{"needs minmax", "          chart_type: rangeArea\n", x, "group_by: { func: minmax, duration: 1h }, or statistics", 8},
		{"needs ohlc", "          chart_type: candlestick\n", "            - { entity: sensor.x, group_by: { duration: 1h } }\n", "func: ohlc", 8},
		{"box elsewhere", "", "            - { entity: sensor.x, group_by: { duration: 1h, func: box } }\n", "group_by func box is for a boxPlot chart", 7},
		{"height", "          height: 50%\n", x, "height: write a number of pixels", 6},
		{"axis id", "          yaxis:\n            - { min: 0 }\n            - { id: b }\n", x, "with several axes, each needs an id", 7},
		{"axis twice", "          yaxis:\n            - id: a\n            - id: a\n", x, `axis id "a" is used twice`, 8},
		{"unknown axis", "          yaxis:\n            - id: temperature\n", "            - { entity: sensor.x, yaxis_id: temprature }\n", `yaxis_id "temprature": use one of the chart's axes: temperature (did you mean "temperature"?)`, 9},
		{"no axes", "", "            - { entity: sensor.x, yaxis_id: right }\n", "the chart has no yaxis with an id", 7},
		{"band entity", "          state_bands:\n            - { states: [heat] }\n", x, "a state band needs an entity id", 7},
		{"band key", "          state_bands:\n            - { entity: climate.x, colour: red }\n", x, `unknown setting "colour" in a state band`, 7},
		{"band opacity", "          state_bands:\n            - { entity: climate.x, opacity: 3 }\n", x, "opacity must be 0–1", 7},
		{"rangeBar bands", "          chart_type: rangeBar\n          state_bands:\n            - { entity: climate.x }\n", "            - entity: climate.x\n", "state_bands does not apply to a rangeBar chart", 7},
		{"not for chart", "          columns: 1\n", x, `"columns" does not apply to a chart section`, 6},
		{"pie thresholds", "          chart_type: pie\n          style:\n            thresholds:\n              - { value: 1 }\n", x, "style.thresholds does not apply to a pie chart", 8},
		{"pie yaxis", "          chart_type: donut\n          yaxis:\n            - { min: 0 }\n", x, "yaxis does not apply to a donut chart, which shows each source's latest value", 7},
		{"pie source curve", "          chart_type: pie\n", "            - entity: sensor.x\n              curve: straight\n", "curve does not apply to a pie chart", 9},
		{"gauge on a line", "          style:\n            gauge: { total: true }\n", x, "style.gauge applies to a radialBar or gauge chart only", 7},
		{"radar on a pie", "          chart_type: pie\n          style:\n            radar: { max: 1 }\n", x, "style.radar applies to a radar chart only", 8},
		{"radar range", "          chart_type: radar\n          style:\n            radar: { min: 5, max: 1 }\n", x, "max must be greater than min", 8},
		{"gauge range", "          chart_type: gauge\n          style:\n            gauge:\n              min: 60\n              max: 50\n", x, "max must be greater than min", 10},
		{"gauge hollow", "          chart_type: gauge\n          style:\n            gauge: { hollow: 10 }\n", x, "style.gauge.hollow applies to a radialBar chart only", 8},
		{"gauge angles", "          chart_type: radialBar\n          style:\n            gauge: { start_angle: 90, end_angle: -90 }\n", x, "end after start", 8},
		{"gauge angle range", "          chart_type: radialBar\n          style:\n            gauge:\n              start_angle: -400\n", x, "style.gauge.start_angle must be -360–360", 9},
		{"radialBar hollow", "          chart_type: radialBar\n          style:\n            gauge:\n              hollow: 99\n", x, "style.gauge.hollow must be 0–95", 9},
		{"gauge key", "          chart_type: radialBar\n          style:\n            gauge: { start: 0 }\n", x, `unknown setting "start" in gauge`, 8},
	}
	for _, c := range cases {
		_, err := Parse("test.yaml", []byte(chartPage(c.settings, c.sources)))
		var errs *Errors
		if !errors.As(err, &errs) {
			t.Errorf("%s: err = %v, want *Errors", c.name, err)
			continue
		}
		found := false
		for _, p := range errs.Problems {
			if strings.Contains(p.Msg, c.want) {
				found = true
				if p.Line != c.line {
					t.Errorf("%s: at line %d, want %d (%s)", c.name, p.Line, c.line, p.Msg)
				}
			}
		}
		if !found {
			t.Errorf("%s: no problem containing %q in:\n%v", c.name, c.want, err)
		}
	}
	// a chart written with items
	_, err := Parse("test.yaml", []byte("pages:\n  - path: a\n    title: A\n    columns:\n      - - type: chart\n          items:\n            - { entity: sensor.x, curve: straight }\n"))
	if err == nil || !strings.Contains(err.Error(), `test.yaml:7: unknown setting "curve": it is a chart source's`) {
		t.Errorf("chart items: %v", err)
	}
	// chart settings on another kind
	_, err = Parse("test.yaml", []byte("pages:\n  - path: a\n    title: A\n    columns:\n      - - type: cells\n          graph_span: 2h\n          items: [{ entity: sensor.x }]\n"))
	if err == nil || !strings.Contains(err.Error(), `"graph_span" does not apply to a cells section`) {
		t.Errorf("graph_span on cells: %v", err)
	}
}

const panelSite = `
controls:
  shields: { name: Shields, entity: switch.shields }
panels:
  - - type: cells
      items:
        - { entity: sensor.crew }
  - buttons:
      - { name: 11-1524 }
      - { tap_action: { action: navigate, navigation_path: /a } }
      - { tap_action: { action: navigate, navigation_path: /b }, name: Two, color: gold }
      - { control: shields }
pages:
  - path: a
    title: A
    columns:
      - - type: cells
          items:
            - { entity: sensor.x }
  - path: b
    title: B
    columns:
      - - type: cells
          items:
            - { entity: sensor.y }
`

// TestPanels: the site's panels are on every page, before its own columns in
// Sections, in either shape.
func TestPanels(t *testing.T) {
	s := mustParse(t, panelSite)
	for _, p := range s.Pages {
		if len(p.Panels) != 2 {
			t.Fatalf("page %s: %d panels", p.Slug, len(p.Panels))
		}
		secs := p.Sections()
		if len(secs) != 3 || len(secs[0]) != 1 || secs[0][0].Elems[0].Entity != "sensor.crew" || secs[1] != nil {
			t.Fatalf("page %s: sections %+v", p.Slug, secs)
		}
	}
	want := []Button{
		{Line: 9, Label: "11-1524"},
		{Line: 10, Page: "a"},
		{Line: 11, Page: "b", Label: "Two", Color: "var(--gold)"},
		{Line: 12, Control: "shields", Look: DefaultButtonLook},
	}
	if got := s.Pages[0].Panels[1].Buttons; !reflect.DeepEqual(got, want) {
		t.Fatalf("buttons:\n got %+v\nwant %+v", got, want)
	}
}

func TestPanelProblems(t *testing.T) {
	cases := []struct {
		name, panels, want string
		line               int
	}{
		{"empty panel", "panels:\n  - []\n", "a panel needs at least one section", 2},
		{"no buttons", "panels:\n  - buttons: []\n", "a sidebar panel needs buttons", 2},
		{"scalar", "panels:\n  - sidebar\n", "a panel is a list of sections, or a mapping with buttons", 2},
		{"panel key", "panels:\n  - buttns: [{ name: X }]\n", `unknown setting "buttns" in a panel (did you mean "buttons"?)`, 2},
		{"button key", "panels:\n  - buttons:\n      - { lable: X }\n", `unknown setting "lable" in a button`, 3},
		{"bad section", "panels:\n  - - type: tiles\n", `section type "tiles"`, 2},
		{"unknown control", "panels:\n  - buttons:\n      - { control: shield }\n", `control "shield" is not defined under controls (did you mean "shields"?)`, 3},
		{"unknown page", "panels:\n  - buttons:\n      - { tap_action: { action: navigate, navigation_path: /c } }\n", "navigation_path /c is not one of the pages", 3},
		{"control and page", "panels:\n  - buttons:\n      - { control: shields, tap_action: { action: navigate, navigation_path: /a } }\n", "a control or a page link, not both", 3},
		{"control label", "panels:\n  - buttons:\n      - control: shields\n        name: S\n", "shows its control's name", 4},
		{"bad color", "panels:\n  - buttons:\n      - { name: X, color: goldd }\n", `color "goldd"`, 3},
	}
	for _, c := range cases {
		// line counts from the panels: two lines of controls come first.
		src := "controls:\n  shields: { name: Shields, entity: switch.shields }\n" + c.panels + page
		_, err := Parse("test.yaml", []byte(src))
		var errs *Errors
		if !errors.As(err, &errs) {
			t.Errorf("%s: err = %v, want *Errors", c.name, err)
			continue
		}
		found := false
		for _, p := range errs.Problems {
			if strings.Contains(p.Msg, c.want) {
				found = true
				if p.Line != c.line+2 {
					t.Errorf("%s: at line %d, want %d (%s)", c.name, p.Line, c.line+2, p.Msg)
				}
			}
		}
		if !found {
			t.Errorf("%s: no problem containing %q in:\n%v", c.name, c.want, err)
		}
	}
}

func sliderPage(settings string) string {
	return "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: slider\n" + settings
}

// A slider section is LCARdS's slider card config, passed on whole.
func TestSliderSection(t *testing.T) {
	s, err := Parse("test.yaml", []byte(sliderPage(`          heading: Bridge
          entity: light.bridge
          preset: pills-left-border
          height: 90
          width: 20rem
          control: { min: 10, max: 90, step: 5, live_update: false }
          style:
            track:
              segments: { count: 12, 1: { color: red } }
          text:
            name: { content: Bridge }
          ranges_attribute: brightness_pct
`)))
	if err != nil {
		t.Fatal(err)
	}
	sec := s.Pages[0].Cols[0][0]
	sl := sec.Slider
	if sec.Kind != KindSlider || sec.Heading != "Bridge" || sl == nil || sl.Entity != "light.bridge" || sl.Height != "90px" || sl.Width != "20rem" || sl.Line != 5 {
		t.Fatalf("section %+v slider %+v", sec, sl)
	}
	want := map[string]any{
		"entity": "light.bridge", "preset": "pills-left-border",
		"control":          map[string]any{"min": 10.0, "max": 90.0, "step": 5.0, "live_update": false},
		"style":            map[string]any{"track": map[string]any{"segments": map[string]any{"count": 12, "1": map[string]any{"color": "red"}}}},
		"text":             map[string]any{"name": map[string]any{"content": "Bridge"}},
		"ranges_attribute": "brightness_pct",
	}
	got := map[string]any{}
	for k, v := range sl.Config {
		if c, ok := v.(map[string]any); ok && k == "control" {
			m := map[string]any{}
			for ck, cv := range c {
				switch cv := cv.(type) {
				case *float64:
					m[ck] = *cv
				case *bool:
					m[ck] = *cv
				default:
					m[ck] = cv
				}
			}
			v = m
		}
		got[k] = v
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("config\n got %v\nwant %v", got, want)
	}

	// default sizes: a row of pills, a bar, a ring, an upright slider
	for preset, hw := range map[string][2]string{"pills-left-border": {"3rem", ""}, "gauge-basic": {"5rem", ""}, "picard-ring": {"14rem", ""},
		"shaped-vertical": {"18rem", "8rem"}, "picard-gauge-column": {"18rem", "8rem"}} {
		s, err := Parse("test.yaml", []byte(sliderPage("          entity: light.x\n          preset: "+preset+"\n")))
		if err != nil {
			t.Fatal(err)
		}
		if sl := s.Pages[0].Cols[0][0].Slider; sl.Height != hw[0] || sl.Width != hw[1] {
			t.Errorf("%s: %s × %s, want %s × %s", preset, sl.Width, sl.Height, hw[1], hw[0])
		}
	}
}

func TestSliderProblems(t *testing.T) {
	cases := []struct{ name, settings, want string }{
		{"no entity", "          preset: ring\n", "test.yaml:5: a slider section needs an entity"},
		{"entity", "          entity: Bridge\n", `test.yaml:6: a slider needs an entity id like light.bridge (got "Bridge")`},
		{"preset", "          entity: light.x\n          preset: pills-left\n", `test.yaml:7: slider preset "pills-left": use one of`},
		{"component", "          entity: light.x\n          component: picrad\n", `test.yaml:7: slider component "picrad": use one of default, picard, demo, shaped, ring (did you mean "picard"?)`},
		{"control key", "          entity: light.x\n          control: { stepp: 1 }\n", `test.yaml:7: unknown setting "stepp" in a slider's control (did you mean "step"?)`},
		{"step", "          entity: light.x\n          control: { step: 0 }\n", "test.yaml:7: control step must be more than 0"},
		{"min is max", "          entity: light.x\n          control: { min: 5, max: 5 }\n", "test.yaml:7: control min and max are the same"},
		{"height", "          entity: light.x\n          height: tall\n", "test.yaml:7: height: write a number of pixels"},
		{"width", "          entity: light.x\n          width: 50%\n", "test.yaml:7: width: write a number of pixels"},
		{"items", "          items: [{ entity: light.x }]\n", `test.yaml:6: unknown setting "items": a slider names one entity`},
		{"animations", "          entity: light.x\n          animations: []\n", `test.yaml:7: unknown setting "animations": LCARdS animates a slider in the browser`},
		{"tap action", "          entity: light.x\n          tap_action: { action: toggle }\n", `test.yaml:7: unknown setting "tap_action": a slider's actions need LCARdS in the browser`},
		{"chart key", "          entity: light.x\n          sources: []\n", `test.yaml:7: unknown setting "sources" in a slider section`},
	}
	for _, c := range cases {
		_, err := Parse("test.yaml", []byte(sliderPage(c.settings)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v\nwant %q", c.name, err, c.want)
		}
	}
}

// check warns of a slider's entity Home Assistant doesn't have.
func TestSliderCheck(t *testing.T) {
	s, err := Parse("test.yaml", []byte(sliderPage("          entity: light.brige\n")))
	if err != nil {
		t.Fatal(err)
	}
	ps := CheckEntities(s, map[string]string{"light.bridge": "on"})
	if len(ps) != 1 || ps[0].Line != 5 || !strings.Contains(ps[0].Msg, "slider entity light.brige is not in Home Assistant (did you mean light.bridge?)") {
		t.Errorf("%+v", ps)
	}
}

// check warns of an entity a slider's settings name that Home Assistant
// doesn't have.
func TestSliderStatesCheck(t *testing.T) {
	s, err := Parse("test.yaml", []byte(sliderPage("          entity: light.bridge\n          text:\n            name: { content: \"{states.sensor.demo_men.state}\" }\n")))
	if err != nil {
		t.Fatal(err)
	}
	ps := CheckEntities(s, map[string]string{"light.bridge": "on", "sensor.demo_mean": "42"})
	if len(ps) != 1 || ps[0].Line != 5 || !strings.Contains(ps[0].Msg, "slider: {states.…} entity sensor.demo_men is not in Home Assistant (did you mean sensor.demo_mean?)") {
		t.Errorf("%+v", ps)
	}
}

// A slider's settings can name other entities, in {states.…} tokens or a
// template's states['…']: it is drawn with their states. Its own entity
// isn't another.
func TestSliderStates(t *testing.T) {
	s, err := Parse("test.yaml", []byte(sliderPage(`          entity: sensor.demo_temperature
          preset: gauge-left-border
          style:
            ranges:
              - { value: "{states.sensor.demo_mean.state}", label: { text: "AVG {states.sensor.demo_mean.state}" } }
              - { min: "{ states.input_number.demo_low.state }", max: "[[[ return states['input_number.demo_high'].state ]]]" }
              - { value: "{states.sensor.demo_temperature.attributes.max}" }
          text:
            name: { content: "{states.climate.bridge.attributes.temperature}" }
`)))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"climate.bridge", "input_number.demo_high", "input_number.demo_low", "sensor.demo_mean"}
	sl := s.Pages[0].Cols[0][0].Slider
	if !slices.Equal(sl.States, want) {
		t.Errorf("states %v, want %v", sl.States, want)
	}
	// what each is read for: a token's state or attribute; a template's, all of it
	reads := map[string]SliderRead{
		"climate.bridge":         {Attributes: []string{"temperature"}},
		"input_number.demo_high": {All: true},
		"input_number.demo_low":  {State: true},
		"sensor.demo_mean":       {State: true},
	}
	if fmt.Sprint(sl.Reads) != fmt.Sprint(reads) {
		t.Errorf("reads %v, want %v", sl.Reads, reads)
	}
	_, err = Parse("test.yaml", []byte(sliderPage("          entity: light.x\n          text:\n            name: { content: \"{states.state}\" }\n")))
	if want := `test.yaml:7: text: "{states." names no entity: write {states.domain.object_id.state}`; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v\nwant %q", err, want)
	}
}

// An item's animations are LCARdS's: the presets the stylesheet draws, on
// the item's entity, while a condition holds.
func TestAnimations(t *testing.T) {
	s := mustParse(t, cellsPage(`{ entity: sensor.x, animations: [
                { trigger: on_entity_change, preset: strobe, duration: 250, essential_motion: true, while: { above: 20, below: 80 } },
                { preset: pulse, enabled: false },
                { trigger: on_entity_change, preset: blink, while: { not_state: "0" } } ] }`))
	tile := s.Pages[0].Cols[0][0].Elems[0].Tile
	if got := view.RenderTile(tile, "50", true); got.Anim != "anim-strobe anim-essential" || !strings.Contains(got.AnimStyle, "animation-duration:250ms") {
		t.Errorf("50: %+v", got)
	}
	if anim(tile, "80") != "anim-blink" || anim(tile, "0") != "" {
		t.Errorf("80 %q, 0 %q", anim(tile, "80"), anim(tile, "0"))
	}
	if always := mustParse(t, cellsPage(`{ entity: sensor.x, animations: [{ preset: pulse }] }`)).Pages[0].Cols[0][0].Elems[0].Tile; anim(always, "1") != "anim-pulse" {
		t.Error("on_load plays always")
	}

	for _, c := range []struct{ item, want string }{
		{`{ entity: sensor.x, animations: [{ preset: glow }] }`, `animation preset "glow": Duotronic LCARS draws blink, strobe, pulse`},
		{`{ entity: sensor.x, animations: [{ trigger: on_entity_change, preset: blink }] }`, "plays while a condition holds: add while"},
		{`{ entity: sensor.x, animations: [{ preset: blink, while: { state: on } }] }`, "while needs trigger: on_entity_change"},
		{`{ entity: sensor.x, animations: [{ trigger: on_tap, preset: blink }] }`, `animation trigger "on_tap"`},
		{`{ entity: sensor.x, animations: [{ preset: blink, loop: 3 }] }`, "loop: 3"},
		{`{ entity: sensor.x, animations: [{ preset: blink, entity: sensor.y }] }`, "watches the item's entity (sensor.x), not sensor.y"},
		{`{ entity: sensor.x, animations: [{ preset: blink, to_state: "on" }] }`, `unknown setting "to_state": a page redraws a value`},
		{`{ entity: sensor.x, animations: [{ trigger: on_entity_change, preset: blink, while: { state: on, above: 2 } }] }`, "state and not_state are each used alone"},
		{`{ entity: sensor.x, animations: [{ preset: blink, duration: { map_range: {} } }] }`, "map_range isn't drawn"},
		{`{ entity: sensor.x, preset: alert_on }`, "preset alert_on is blink_on"},
	} {
		_, err := Parse("test.yaml", []byte(cellsPage(c.item)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.item, err, c.want)
		}
	}
}

func cellsPage(item string) string {
	return "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: cells\n          items:\n            - " + item + "\n"
}

// A chart that adds up a source's every reading over more than two days is
// warned about: statistics draw it from far fewer rows. A line is thinned,
// and statistics or a short span need no warning.
func TestChartLongHistoryWarning(t *testing.T) {
	for _, c := range []struct {
		settings, source string
		warn             bool
	}{
		{"          chart_type: heatmap\n          graph_span: 7d\n", "            - { entity: sensor.a }\n", true},
		{"          chart_type: line\n          graph_span: 7d\n", "            - { entity: sensor.a, group_by: { duration: 1h, func: avg } }\n", true},
		{"          chart_type: line\n          graph_span: 7d\n", "            - { entity: sensor.a }\n", false},
		{"          chart_type: heatmap\n          graph_span: 7d\n", "            - { entity: sensor.a, statistics: { period: hour } }\n", false},
		{"          chart_type: heatmap\n          graph_span: 2d\n", "            - { entity: sensor.a }\n", false},
		{"          chart_type: gauge\n          graph_span: 7d\n", "            - { entity: sensor.a }\n", false},
	} {
		s, err := Parse("test.yaml", []byte(chartPage(c.settings, c.source)))
		if err != nil {
			t.Fatalf("%s%s: %v", c.settings, c.source, err)
		}
		warned := false
		for _, w := range s.Warnings {
			warned = warned || strings.Contains(w.Msg, "statistics: { period: hour }")
		}
		if warned != c.warn {
			t.Errorf("%s%s: warned %v, want %v (%v)", c.settings, c.source, warned, c.warn, s.Warnings)
		}
	}
}

// A control's button shows its name unless show_name says not, and its
// state with show_state or state_content; each place can show it
// otherwise.
func TestButtonLooks(t *testing.T) {
	s := mustParse(t, `
controls:
  porch: { name: Porch, entity: light.porch }
  bridge: { name: Bridge, entity: light.bridge, show_state: true }
  room: { name: Room, entity: light.room, state_content: [brightness, state] }
  hall: { name: Hall, entity: light.hall, show_name: false }
panels:
  - buttons:
      - { control: bridge, show_state: false }
      - { control: porch }
pages:
  - path: a
    title: A
    quick_actions: [porch, { control: room, show_name: false, state_content: brightness }]
    columns:
      - - type: controls
          groups: [[hall, { control: porch, show_state: true }]]
`)
	looks := map[string]ButtonLook{}
	for _, c := range s.Controls {
		looks[c.ID] = c.Look
	}
	for id, want := range map[string]ButtonLook{
		"porch":  {ShowName: true},
		"bridge": {ShowName: true, ShowState: true},
		"room":   {ShowName: true, ShowState: true, StateContent: []string{"brightness", "state"}},
		"hall":   {},
	} {
		if !reflect.DeepEqual(looks[id], want) {
			t.Errorf("control %s: %+v, want %+v", id, looks[id], want)
		}
	}
	p := s.Pages[0]
	if b := p.Panels[0].Buttons; !reflect.DeepEqual(b[0].Look, ButtonLook{ShowName: true}) || !reflect.DeepEqual(b[1].Look, ButtonLook{ShowName: true}) {
		t.Errorf("panel buttons: %+v", b)
	}
	want := []Placed{{ID: "porch", Look: ButtonLook{ShowName: true}}, {ID: "room", Look: ButtonLook{ShowState: true, StateContent: []string{"brightness"}}}}
	if !reflect.DeepEqual(p.Controls, want) {
		t.Errorf("page controls: %+v", p.Controls)
	}
	want = []Placed{{ID: "hall", Look: ButtonLook{}}, {ID: "porch", Look: ButtonLook{ShowName: true, ShowState: true}}}
	if got := p.Cols[0][0].Groups[0]; !reflect.DeepEqual(got, want) {
		t.Errorf("group: %+v", got)
	}

	for _, c := range []struct{ name, src, want string }{
		{"state_content hidden", "controls:\n  a: { name: A, entity: light.a, show_state: false, state_content: brightness }\n", "with show_state: false nothing shows it"},
		{"a time", "controls:\n  a: { name: A, entity: light.a, state_content: last_changed }\n", "a button shows no times"},
		{"not an attribute", "controls:\n  a: { name: A, entity: light.a, state_content: Bright Ness }\n", `state_content "Bright Ness"`},
		{"on a page link", "panels:\n  - buttons:\n      - { name: A, tap_action: { action: navigate, navigation_path: /a }, show_state: true }\n" + page, "show_state is for a control or an entity button"},
		{"unknown in a place", "controls:\n  a: { name: A, entity: light.a }\npages:\n  - path: a\n    title: A\n    quick_actions: [{ control: a, show_icon: true }]\n    columns:\n      - - type: cells\n          items: [{ entity: sensor.x }]\n", `unknown setting "show_icon" in a control's place`},
		{"undefined in a place", "controls:\n  a: { name: A, entity: light.a }\npages:\n  - path: a\n    title: A\n    quick_actions: [{ control: b }]\n    columns:\n      - - type: cells\n          items: [{ entity: sensor.x }]\n", `quick action "b" is not a control defined`},
	} {
		if _, err := Parse("test.yaml", []byte(c.src)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// A control's color: one color, its color lit, or { active, inactive,
// unavailable }; its text_color the same, one color every state's; a
// place's adds to them.
func TestControlColors(t *testing.T) {
	s := mustParse(t, `
controls:
  a: { name: A, entity: light.a, color: red, text_color: white }
  b: { name: B, entity: light.b, color: { inactive: "#123456", unavailable: black }, text_color: { unavailable: red } }
panels:
  - buttons:
      - { control: a, color: { inactive: gray }, text_color: { active: black } }
      - { name: Label, color: bluey, text_color: ice }
pages:
  - path: p
    title: P
    quick_actions: [{ control: b, color: sunflower }]
    columns: [[{ type: cells, items: [{ entity: sensor.a }] }]]
`)
	white := StateColors{"white", "white", "white"}
	if l := s.Controls[0].Look; l.Color != (StateColors{Active: "var(--red)"}) || l.Text != white {
		t.Errorf("a: %+v", l)
	}
	if l := s.Pages[0].Panels[0].Buttons[0].Look; l.Color != (StateColors{"var(--red)", "var(--gray)", ""}) || l.Text != (StateColors{"black", "white", "white"}) {
		t.Errorf("a in the panel: %+v", l)
	}
	if bt := s.Pages[0].Panels[0].Buttons[1]; bt.Color != "var(--bluey)" || bt.TextColor != "var(--ice)" {
		t.Errorf("label: %+v", bt)
	}
	if l := s.Pages[0].Controls[0].Look; l.Color != (StateColors{"var(--sunflower)", "#123456", "black"}) || l.Text != (StateColors{Unavailable: "var(--red)"}) {
		t.Errorf("b on the page: %+v", l)
	}
	for _, c := range []struct{ src, want string }{
		{"controls:\n  a: { name: A, entity: light.a, color: { on: red } }\n", `unknown setting "on"`},
		{"controls:\n  a: { name: A, entity: light.a, color: { active: \"theme:colors.ui.primary\" } }\n", "needs LCARdS running in the browser"},
		{"controls:\n  a: { name: A, entity: light.a, color: {} }\n", "color: one color, or active, inactive and unavailable"},
		{"controls:\n  a: { name: A, entity: light.a, text_color: {} }\n", "text_color: one color, or active, inactive and unavailable"},
		{"panels:\n  - buttons:\n      - { name: L, color: { active: red } }\n", "a page link or a label has one color"},
		{"panels:\n  - buttons:\n      - { name: L, text_color: { active: red } }\n", "a page link or a label has one color"},
	} {
		src := c.src + "pages:\n  - path: p\n    title: P\n    columns: [[{ type: cells, items: [{ entity: sensor.a }] }]]\n"
		if _, err := Parse("t.yaml", []byte(src)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v, want %q", err, c.want)
		}
	}
}

// A sidebar panel's buttons share its height down to MinButton: check
// warns when the shortest page's screen can't hold them.
func TestPanelButtonsFit(t *testing.T) {
	site := func(n int, screen string) string {
		var bs strings.Builder
		for i := 0; i < n; i++ {
			fmt.Fprintf(&bs, "      - { name: B%d }\n", i)
		}
		return "panels:\n  - buttons:\n" + bs.String() +
			"pages:\n  - path: a\n    title: A\n    columns: [[{ type: cells, items: [{ entity: sensor.a }] }]]\n" +
			"  - path: b\n    title: B\n    screen: " + screen + "\n    columns: [[{ type: cells, items: [{ entity: sensor.a }] }]]\n"
	}
	// 768 - 10 holds 17 buttons of 44px.
	if s := mustParse(t, site(17, "1366x768")); len(s.Warnings) != 0 {
		t.Errorf("17 at 768: %+v", s.Warnings)
	}
	s := mustParse(t, site(18, "1366x768"))
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0].Msg, `a sidebar panel of 18 buttons: page "b"'s 1366x768 screen holds 17`) {
		t.Errorf("18 at 768: %+v", s.Warnings)
	}
}

// A readout shows any state: max is optional, states give its words, and
// check warns only about max or segments on an entity that isn't a number.
func TestReadoutStates(t *testing.T) {
	s := mustParse(t, `
pages:
  - path: a
    title: A
    columns:
      - - type: readouts
          items:
            - { entity: binary_sensor.motion, name: Motion, preset: motion }
            - { entity: person.demo, name: Captain }
            - { entity: sensor.temp, max: 90 }
            - { entity: binary_sensor.door, max: 1 }
`)
	els := s.Pages[0].Cols[0][0].Elems
	if ro := els[0].Readout; ro.States["on"] != "MOTION" || ro.Colors != nil {
		t.Errorf("motion: %+v", ro)
	}
	if els[2].Readout.Colors == nil {
		t.Error("sensor.temp: no colors by value")
	}
	states := map[string]string{"binary_sensor.motion": "on", "person.demo": "home", "sensor.temp": "70", "binary_sensor.door": "off"}
	got := strings.Join(Format("site.yaml", "warning: ", CheckEntities(s, states)), "\n")
	if want := `site.yaml:11: warning: binary_sensor.door is "off", not a number: a readout's max and segments only color a number`; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if _, err := Parse("t.yaml", []byte("pages:\n  - path: a\n    title: A\n    columns:\n      - - type: readouts\n          items: [{ entity: sensor.a, min: 5 }]\n")); err == nil || !strings.Contains(err.Error(), "give max too") {
		t.Errorf("min without max: %v", err)
	}
}

// The sidebar: buttons as a panel's, entity buttons among them with a
// control's settings, a warning for each page nothing links, and no more
// buttons than the shortest screen holds.
func TestSidebar(t *testing.T) {
	s := mustParse(t, `
controls:
  porch: { name: Porch, entity: light.porch }
panels:
  - buttons:
      - { entity: sensor.deck_temperature, state_content: [state, battery_level] }
      - { tap_action: { action: navigate, navigation_path: /c } }
sidebar:
  - { tap_action: { action: navigate, navigation_path: /a } }
  - { entity: binary_sensor.motion, name: Motion, states: { "on": MOTION }, show_name: false, color: { active: red }, text_color: white }
  - { control: porch }
  - { name: 47-0251 }
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.a }] }]]
  - path: b
    title: B
    columns: [[{ type: cells, items: [{ entity: sensor.a }] }]]
  - path: c
    title: C
    columns: [[{ type: cells, items: [{ entity: sensor.a }] }]]
`)
	if len(s.Sidebar) != 4 || s.Sidebar[0].Page != "a" || s.Sidebar[2].Control != "porch" || s.Sidebar[3].Label != "47-0251" {
		t.Fatalf("sidebar: %+v", s.Sidebar)
	}
	motion := s.Sidebar[1]
	if motion.StateID != "state-1" || motion.States["on"] != "MOTION" || motion.Label != "Motion" ||
		motion.Look.ShowName || !motion.Look.ShowState || motion.Look.Color != (StateColors{Active: "var(--red)"}) || motion.Look.Text != (StateColors{"white", "white", "white"}) {
		t.Errorf("motion: %+v", motion)
	}
	deck := s.Pages[0].Panels[0].Buttons[0]
	if deck.StateID != "state-0" || !deck.Look.ShowName || !slices.Equal(deck.Look.StateContent, []string{"state", "battery_level"}) {
		t.Errorf("deck: %+v", deck)
	}
	// c is linked from the panel; b from nothing.
	if len(s.Warnings) != 1 || !strings.Contains(s.Warnings[0].Msg, `page "b" has no link in the sidebar or a sidebar panel`) {
		t.Errorf("warnings: %+v", s.Warnings)
	}
	got := strings.Join(Format("site.yaml", "warning: ", CheckEntities(s, map[string]string{"light.porch": "on", "sensor.a": "1", "binary_sensor.motion": "off"})), "\n")
	if want := `site.yaml:6: warning: button: entity sensor.deck_temperature is not in Home Assistant`; got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if s := mustParse(t, "pages:\n  - path: a\n    title: A\n    columns: [[{ type: cells, items: [{ entity: sensor.a }] }]]\n"); s.Sidebar != nil {
		t.Errorf("no sidebar: %+v", s.Sidebar)
	}

	page := "pages:\n  - path: a\n    title: A\n    columns: [[{ type: cells, items: [{ entity: sensor.a }] }]]\n"
	for _, c := range []struct{ src, want string }{
		{"sidebar: []\n", "sidebar needs buttons"},
		{"controls:\n  c: { name: C, entity: light.c }\nsidebar:\n  - { entity: light.c, control: c }\n", "one of them"},
		{"sidebar:\n  - { entity: light.c, tap_action: { action: navigate, navigation_path: /a } }\n", "one of them"},
		{"sidebar:\n  - { name: X, states: { \"on\": A } }\n", "give it an entity"},
		{"sidebar:\n  - { entity: Motion }\n", `entity "Motion"`},
		{"sidebar:\n  - { tap_action: { action: navigate, navigation_path: /nope } }\n", "/nope is not one of the pages"},
		{"sidebar:\n  - { name: X, color: { active: red } }\n", "a page link or a label has one color"},
		{"sidebar:\n  - { entity: sensor.a, show_state: false, state_content: [state] }\n", "with show_state: false nothing shows it"},
		{"sidebar:\n" + strings.Repeat("  - { name: X }\n", 7) + "pages:\n  - { path: a, title: A, screen: 800x480, columns: [[{ type: cells, items: [{ entity: sensor.a }] }]] }\n",
			`t.yaml:8: the sidebar has 7 buttons: page "a"'s 800x480 screen holds 6, each at least 44px`},
	} {
		src := c.src
		if !strings.Contains(src, "pages:") {
			src += page
		}
		if _, err := Parse("t.yaml", []byte(src)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: %v, want %q", c.src, err, c.want)
		}
	}
}

// rounded takes one of PillRounded, on a cell or a control in a section's
// group; not on another item type or on a banner control.
func TestRoundedProblems(t *testing.T) {
	for _, tc := range []struct{ name, yaml, want string }{
		{"a misspelled value", `
pages:
  - path: p
    title: P
    columns:
      - - type: cells
          items:
            - { entity: sensor.demo, rounded: round }
`, `rounded "round": write one of both, none, left, right`},
		{"a meter", `
pages:
  - path: p
    title: P
    columns:
      - - type: meters
          items:
            - { entity: sensor.demo, max: 10, rounded: both }
`, `"rounded" does not apply to a meters item`},
		{"a banner control", `
controls:
  bridge: { entity: light.bridge }
pages:
  - path: p
    title: P
    quick_actions: [{ control: bridge, rounded: left }]
    columns:
      - - type: cells
          items:
            - { entity: sensor.demo }
`, "rounded applies to a control in a controls section's groups"},
	} {
		_, err := Parse("r.yaml", []byte(tc.yaml))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want one containing %q", tc.name, err, tc.want)
		}
	}
}
