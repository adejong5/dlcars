package slider

import (
	"context"
	"slices"
	"strings"
	"testing"

	"modernc.org/quickjs"
)

var bridge = &State{State: "on", Attributes: map[string]any{
	"brightness": 160.0, "friendly_name": "Bridge", "supported_color_modes": []string{"brightness"}}}

func request(preset string, w, h int) Request {
	return Request{Config: map[string]any{"entity": "light.bridge", "preset": preset}, State: bridge,
		Width: w, Height: h, Vars: map[string]string{"--primary-color": "#ff9900"}, ID: "s0", Page: "bridge"}
}

// Every LCARdS slider preset draws, with its control where LCARdS puts it,
// its ids its own and its colors resolved.
func TestPresets(t *testing.T) {
	e := New(1)
	defer e.Close()
	cases := []struct {
		preset string
		w, h   int
		kind   string
	}{
		{"pills-basic", 400, 60, "range"}, {"pills-left-border", 400, 70, "range"}, {"pills-left-border-rounded", 400, 70, "range"},
		{"gauge-basic", 400, 90, "range"}, {"gauge-left-border", 400, 90, "range"}, {"gauge-left-border-rounded", 400, 90, "range"},
		{"shaped-horizontal", 400, 90, "range"}, {"shaped-vertical", 120, 300, "vertical"},
		{"ring", 220, 220, "ring"}, {"picard-ring", 220, 220, "ring"},
		{"picard-gauge-vertical", 160, 400, "vertical"}, {"picard-gauge-column", 140, 400, "vertical"},
	}
	for _, c := range cases {
		r, err := e.Draw(context.Background(), request(c.preset, c.w, c.h))
		if err != nil {
			t.Fatalf("%s: %v", c.preset, err)
		}
		if !strings.Contains(r.HTML, "<svg") || r.Control == nil || r.Control.Kind != c.kind {
			t.Errorf("%s: control %+v, want %s", c.preset, r.Control, c.kind)
			continue
		}
		if r.Control.Width <= 0 || r.Control.Height <= 0 || r.Control.Max != 100 {
			t.Errorf("%s: control %+v", c.preset, r.Control)
		}
		if int(r.Value+0.5) != 63 { // brightness 160 of 255
			t.Errorf("%s: value %v, want 63", c.preset, r.Value)
		}
		if strings.Contains(r.HTML, "var(") || strings.Contains(r.HTML, "url(#") || strings.Contains(r.HTML, "slider-input-overlay") {
			t.Errorf("%s: drawing not made fit for the page", c.preset)
		}
		if strings.Contains(strings.ToLower(r.HTML), "pathlength") { // Safari reads it from 14
			t.Errorf("%s: dashes in fractions of a pathLength", c.preset)
		}
		if strings.Contains(r.HTML, ` id="track-zone"`) || !strings.Contains(r.HTML, ` id="s0-track-zone"`) {
			t.Errorf("%s: ids not the slider's own", c.preset)
		}
		if len(r.Errors) > 0 {
			t.Errorf("%s: %v", c.preset, r.Errors)
		}
	}
}

// A value, or a touch on a ring, is set with LCARdS's service call.
func TestSend(t *testing.T) {
	e := New(1)
	defer e.Close()
	req := request("pills-basic", 400, 60)
	v := 20.0
	req.Value, req.Send = &v, true
	r, err := e.Draw(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if r.Value != 20 || r.Call == nil || r.Call.Domain != "light" || r.Call.Service != "turn_on" ||
		r.Call.Data["entity_id"] != "light.bridge" || r.Call.Data["brightness"] != 51.0 {
		t.Errorf("value 20: %v %+v", r.Value, r.Call)
	}

	req = request("ring", 220, 220)
	req.Point, req.Send = &Point{X: 0.5, Y: 0}, true // the top of the ring: its middle
	r, err = e.Draw(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if r.Value != 50 || r.Fraction == nil || r.Call == nil || r.Call.Data["brightness"] != 128.0 {
		t.Errorf("ring top: %v %v %+v", r.Value, r.Fraction, r.Call)
	}

	req = request("shaped-vertical", 120, 300)
	req.Point, req.Send = &Point{X: 0.5, Y: 0.25}, true
	if r, err = e.Draw(context.Background(), req); err != nil || r.Value != 75 {
		t.Errorf("vertical, a quarter down: %v %v", r.Value, err)
	}
}

// LCARdS checks the config against its schema; a sensor's slider is locked.
func TestConfig(t *testing.T) {
	e := New(1)
	defer e.Close()
	req := request("pills-basic", 400, 60)
	req.Config["control"] = map[string]any{"step": "big"}
	r, err := e.Draw(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Errors) == 0 {
		t.Error("no finding for control.step: big")
	}

	req = Request{Config: map[string]any{"entity": "sensor.deck_1", "preset": "gauge-basic"},
		State: &State{State: "21.4", Attributes: map[string]any{"unit_of_measurement": "°C"}}, Width: 400, Height: 90, ID: "s1", Page: "p"}
	if r, err = e.Draw(context.Background(), req); err != nil || r.Control != nil {
		t.Errorf("sensor: control %+v, %v; want none", r.Control, err)
	}
}

// The bundle's WeakMap (see tools/lcardsslider/prelude.js) behaves as one,
// whether a key can take a property or not.
func TestWeakMap(t *testing.T) {
	e := New(1)
	defer e.Close()
	var got any
	if err := e.pool.Do(func(vm *quickjs.VM) error {
		var err error
		got, err = vm.Eval(`(function () {
			var m = new WeakMap(), a = {}, f = Object.freeze({}), out = [];
			m.set(a, 1).set(f, 2);
			out.push(m.get(a), m.get(f), m.has(a), m.has({}), Object.keys(a).length);
			m.set(a, 3);
			out.push(m.get(a), m['delete'](a), m.has(a), m['delete'](f), m.has(f));
			try { m.set('x', 1); out.push('no error'); } catch (e) { out.push('TypeError'); }
			return out.join(' ');
		})()`, quickjs.EvalGlobal)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if want := "1 2 true false 0 3 true false true false TypeError"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// An alert's sound is LCARdS's: its scheme's file, unless an override
// (the device's over the user's over the global ones) says otherwise.
func TestAlertSound(t *testing.T) {
	e := New(1)
	defer e.Close()
	cases := []struct {
		name     string
		req      SoundRequest
		url, uns string
	}{
		{"scheme", SoundRequest{Event: "alert_red", Schemes: []string{"lcards_default"}}, "/lcards/sounds/lcards_default/alert_red.mp3", ""},
		{"no scheme", SoundRequest{Event: "alert_red", Schemes: []string{"none"}}, "", ""},
		{"stale scheme falls through", SoundRequest{Event: "alert_clear", Schemes: []string{"gone", "lcards_default"}}, "/lcards/sounds/lcards_default/alert_clear.mp3", ""},
		{"global override, a pack's asset", SoundRequest{Event: "alert_red", Schemes: []string{"lcards_default"},
			Overrides: [3]map[string]any{{"alert_red": "tng_red_alert_1"}}}, "/lcards/sounds/lcards_alerts/tng_red_alert_1.mp3", ""},
		{"device over user over global", SoundRequest{Event: "alert_red", Schemes: []string{"none"},
			Overrides: [3]map[string]any{{"alert_red": "tng_red_alert_1"}, {"alert_red": "tng_red_alert_2"}, {"alert_red": "/local/klaxon.mp3"}}}, "/local/klaxon.mp3", ""},
		{"muted", SoundRequest{Event: "alert_red", Schemes: []string{"lcards_default"}, Overrides: [3]map[string]any{nil, {"alert_red": nil}}}, "", ""},
		{"custom scheme skips global", SoundRequest{Event: "alert_blue", Schemes: []string{"custom:bridge"},
			Custom:    map[string]map[string]any{"custom:bridge": {"alert_blue": "voy_blue_alert"}},
			Overrides: [3]map[string]any{{"alert_blue": "tng_red_alert_1"}}}, "/lcards/sounds/lcards_alerts/voy_blue_alert.mp3", ""},
		{"media library", SoundRequest{Event: "alert_red", Schemes: []string{"none"}, Overrides: [3]map[string]any{{"alert_red": "media-source://media_source/local/a.mp3"}}}, "", "media-source://media_source/local/a.mp3"},
	}
	for _, c := range cases {
		url, uns, err := e.AlertSound(c.req)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if url != c.url || uns != c.uns {
			t.Errorf("%s: %q %q, want %q %q", c.name, url, uns, c.url, c.uns)
		}
	}
}

// A site file's template that recurses without end fails on QuickJS's
// limit on call depth, and the next slider draws. (One that allocates
// without end meets the engine's memory limit: jsvm's TestMemoryLimit.)
func TestRunawayTemplate(t *testing.T) {
	e := New(1)
	defer e.Close()
	req := request("pills-basic", 400, 60)
	req.Config["text"] = map[string]any{"value": map[string]any{"content": "[[[ function f(n) { return f(n + 1) + 1 } return f(0) ]]]"}}
	e.Draw(context.Background(), req) // fails, or LCARdS shows nothing for the template
	req = request("pills-basic", 400, 60)
	req.Config["text"] = map[string]any{"value": map[string]any{"content": "[[[ return 'ZQ' + (6 * 7) ]]]"}}
	if r, err := e.Draw(context.Background(), req); err != nil || !strings.Contains(r.HTML, "ZQ42") {
		t.Errorf("after a runaway template: %v", err)
	}
}

// A marker and its label can follow another entity, named in a
// {states.…} token: drawn with its state, and left out while it is unknown.
func TestOtherEntityMarker(t *testing.T) {
	e := New(1)
	defer e.Close()
	for _, known := range []bool{false, true} {
		req := request("gauge-left-border", 400, 90)
		req.Config["style"] = map[string]any{"ranges": []any{map[string]any{
			"value": "{states.sensor.demo_mean.state}", "color": "#00ff00",
			"label": map[string]any{"text": "AVG {states.sensor.demo_mean.state}"}}}}
		if known {
			req.States = map[string]State{"sensor.demo_mean": {State: "42", Attributes: map[string]any{}}}
		}
		r, err := e.Draw(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Contains(r.HTML, "AVG 42") && strings.Contains(r.HTML, "#00ff00"); got != known {
			t.Errorf("with the state %v: marker drawn %v", known, got)
		}
		if len(r.Errors) > 0 {
			t.Errorf("%v", r.Errors)
		}
	}
}

// A drawing names the entities the card asked for that it wasn't given,
// such as one a template builds the id of, but not a part of an id (LCARdS
// scans states['input_number.' + room …] for 'input_number.'); given it, the
// marker is drawn and nothing is missing.
func TestMissing(t *testing.T) {
	e := New(1)
	defer e.Close()
	req := request("gauge-left-border", 400, 90)
	req.Config["style"] = map[string]any{"ranges": []any{map[string]any{
		"value": "[[[ const room = 'bridge'; return states['input_number.' + room + '_target'].state ]]]", "color": "#00ff00"}}}
	r, err := e.Draw(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(r.Missing, []string{"input_number.bridge_target"}) || strings.Contains(r.HTML, "#00ff00") {
		t.Errorf("not given it: missing %v, marker drawn %v", r.Missing, strings.Contains(r.HTML, "#00ff00"))
	}
	req.States = map[string]State{"input_number.bridge_target": {State: "60", Attributes: map[string]any{}}}
	if r, err = e.Draw(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(r.Missing) != 0 || !strings.Contains(r.HTML, "#00ff00") {
		t.Errorf("given it: missing %v, marker drawn %v", r.Missing, strings.Contains(r.HTML, "#00ff00"))
	}
	if rd := r.Reads["input_number.bridge_target"]; !rd.State || rd.All || len(rd.Attributes) != 0 {
		t.Errorf("read of it %+v, want its state alone", rd)
	}
}

// A drawing says what it read of each entity it was given: its state, its
// attributes by name, or all of it when a template lists its keys.
func TestReads(t *testing.T) {
	e := New(1)
	defer e.Close()
	for _, tc := range []struct {
		template string
		want     Read
	}{
		{"return states['climate.bridge'].attributes.temperature", Read{Attributes: []string{"temperature"}}},
		{"return states['climate.bridge'].state + states['climate.bridge'].attributes.unit", Read{State: true, Attributes: []string{"unit"}}},
		{"return Object.keys(states['climate.bridge'].attributes).length", Read{All: true}},
		{"return JSON.stringify(states['climate.bridge']).length", Read{All: true}},
		{"return states['climate.bridge'] ? 'here' : 'gone'", Read{}}, // looked up alone
	} {
		req := request("gauge-left-border", 400, 90)
		req.Config["text"] = map[string]any{"name": map[string]any{"show": true, "content": "[[[ " + tc.template + " ]]]"}}
		req.States = map[string]State{"climate.bridge": {State: "heat", Attributes: map[string]any{"temperature": 70, "unit": "F"}}}
		r, err := e.Draw(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		got, asked := r.Reads["climate.bridge"]
		if !asked {
			t.Errorf("%s: not among those it looked up", tc.template)
		}
		if got.All != tc.want.All || !tc.want.All && (got.State != tc.want.State || !slices.Equal(got.Attributes, tc.want.Attributes)) {
			t.Errorf("%s: read %+v, want %+v", tc.template, got, tc.want)
		}
		if _, own := r.Reads[req.Config["entity"].(string)]; own {
			t.Errorf("%s: its own entity's read is reported", tc.template)
		}
	}
}
