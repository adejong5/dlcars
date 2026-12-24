package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/site"
)

func sliderServer(t *testing.T) *Server {
	t.Helper()
	st, err := site.Parse("site.yaml", []byte(`
pages:
  - path: bridge
    title: Bridge
    columns:
      - - type: slider
          heading: Lights
          entity: light.bridge
          preset: pills-basic
        - type: slider
          entity: light.bridge
          preset: ring
        - type: slider
          entity: sensor.deck_1
          preset: gauge-basic
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("ex", "site.yaml", st)
	return srv
}

func sliderPost(id string, form url.Values) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/ex/_/slider/"+id, strings.NewReader(form.Encode()))
	req.Header.Set("HX-Request", "true")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

// A slider's box asks for its drawing; the drawing comes with the control
// the page sets the value with, where LCARdS puts its own.
func TestSliderDrawing(t *testing.T) {
	srv := sliderServer(t)
	h := srv.Handler()
	mustContain(t, get(t, h, "/ex/bridge", nil),
		`<div class="slider" id="bridge-slider0" hx-get="_/cells/bridge-slider0" hx-trigger="load, resized, sse:bridge-slider0, dlcars-alert from:body" style="height:3rem">`,
		`id="bridge-slider1"`, `style="height:14rem"`)
	if ids := exIndex(srv).slidersByEnt["light.bridge"]; len(ids) != 2 {
		t.Errorf("light.bridge's sliders: %v", ids)
	}

	part := get(t, h, "/ex/_/cells/bridge-slider0?w=400&h=60", nil)
	mustContain(t, part, `<div class="slider-draw" id="bridge-slider0-draw">`, `width="400" height="60"`,
		`<input type="range" class="slider-range" name="v" min="0" max="100" step="1"`,
		`hx-post="_/slider/bridge-slider0" hx-trigger="slide, slideend" hx-target="#bridge-slider0-draw"`,
		`id="bridge-slider0-track-zone"`)
	mustContain(t, get(t, h, "/ex/_/cells/bridge-slider1?w=220&h=220", nil),
		`<div class="slider-touch slider-ring" data-slider="bridge-slider1"`, `hx-trigger="slide, slideend"`)

	// a sensor's slider only shows its value
	part = get(t, h, "/ex/_/cells/bridge-slider2?w=400&h=90", nil)
	if strings.Contains(part, "slider-range") || strings.Contains(part, "slider-touch") {
		t.Error("a sensor's slider has a control")
	}
}

// A value the page sends is set with LCARdS's service call, and the answer
// is the slider drawn at it.
func TestSliderSets(t *testing.T) {
	srv := sliderServer(t)
	h := srv.Handler()

	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, sliderPost("bridge-slider0", url.Values{"v": {"20"}, "w": {"400"}, "h": {"60"}}))
	if rr.Code != http.StatusOK || !strings.HasPrefix(rr.Body.String(), `<div class="slider-draw" id="bridge-slider0-draw">`) || strings.Contains(rr.Body.String(), "slider-range") {
		t.Fatalf("set: %d %.200s", rr.Code, rr.Body.String())
	}
	if st, _ := srv.src.State("light.bridge"); st.State != "on" || st.Attributes["brightness"] != 51.0 {
		t.Errorf("light.bridge after 20%%: %s %v", st.State, st.Attributes)
	}

	// a touch on the ring: its top is its middle
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, sliderPost("bridge-slider1", url.Values{"x": {"0.5"}, "y": {"0"}, "w": {"220"}, "h": {"220"}}))
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `data-fraction="0.5"`) {
		t.Fatalf("ring: %d %.200s", rr.Code, rr.Body.String())
	}
	if st, _ := srv.src.State("light.bridge"); st.Attributes["brightness"] != 128.0 {
		t.Errorf("light.bridge after the ring's middle: %v", st.Attributes)
	}

	cases := []struct {
		name string
		req  *http.Request
		code int
	}{
		{"locked", sliderPost("bridge-slider2", url.Values{"v": {"5"}}), http.StatusConflict},
		{"unknown", sliderPost("bridge-slider9", url.Values{"v": {"5"}}), http.StatusNotFound},
		{"no value", sliderPost("bridge-slider0", url.Values{}), http.StatusBadRequest},
	}
	plain := sliderPost("bridge-slider0", url.Values{"v": {"5"}})
	plain.Header.Del("HX-Request")
	cases = append(cases, struct {
		name string
		req  *http.Request
		code int
	}{"not htmx", plain, http.StatusForbidden})
	for _, c := range cases {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, c.req)
		if rr.Code != c.code {
			t.Errorf("%s: %d, want %d", c.name, rr.Code, c.code)
		}
	}
}

// A slider whose settings name another entity is drawn with its state,
// redrawn when it changes, and in mock mode given a value on the track.
func TestSliderOtherEntity(t *testing.T) {
	st, err := site.Parse("site.yaml", []byte(`
pages:
  - path: bridge
    title: Bridge
    columns:
      - - type: slider
          entity: sensor.demo_temperature
          preset: gauge-left-border
          control: { min: 50, max: 90 }
          style:
            ranges:
              - { value: "{states.input_number.demo_target.state}", color: "#00ff00", label: { text: "SET {states.input_number.demo_target.state}" } }
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("ex", "site.yaml", st)
	ix := exIndex(srv)
	if ids := ix.slidersByEnt["input_number.demo_target"]; len(ids) != 1 || ids[0] != "bridge-slider0" || !ix.shows("input_number.demo_target") {
		t.Errorf("input_number.demo_target's sliders: %v", ids)
	}
	target, ok := srv.src.State("input_number.demo_target")
	f, err := strconv.ParseFloat(target.State, 64)
	if !ok || err != nil || f < 50 || f > 90 {
		t.Fatalf("mock target %q, want a number from 50 to 90", target.State)
	}
	mustContain(t, get(t, srv.Handler(), "/ex/_/cells/bridge-slider0?w=400&h=90", nil), "SET "+target.State, "#00ff00")
}

// A slider is drawn with only what its settings read of another entity, so
// a change to the rest of it draws the same request (kept, not drawn
// again); a template's states['…'] reads all of it.
func TestSliderStatesRead(t *testing.T) {
	st, err := site.Parse("site.yaml", []byte(`
pages:
  - path: bridge
    title: Bridge
    columns:
      - - type: slider
          entity: sensor.demo_temperature
          style:
            ranges:
              - { value: "{states.climate.bridge.attributes.target_temp_low}" }
              - { value: "{states.input_number.demo_low.state}" }
              - { value: "[[[ return states['climate.ready_room'].attributes.temperature ]]]" }
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("ex", "site.yaml", st)
	sl := exIndex(srv).sliderByID["bridge-slider0"]
	srv.src.CallService("climate", "set_temperature", map[string]any{"target_temp_low": 65.0, "temperature": 70.0}, map[string]any{"entity_id": "climate.bridge"})
	srv.src.CallService("climate", "set_temperature", map[string]any{"temperature": 71.0}, map[string]any{"entity_id": "climate.ready_room"})
	_, others := srv.sliderStates("ex", "bridge-slider0", sl, "")
	if b := others["climate.bridge"]; b.State != "" || len(b.Attributes) != 1 || b.Attributes["target_temp_low"] != 65.0 {
		t.Errorf("climate.bridge: %+v, want target_temp_low alone", b)
	}
	if n := others["input_number.demo_low"]; n.State == "" || len(n.Attributes) != 0 {
		t.Errorf("input_number.demo_low: %+v, want its state alone", n)
	}
	if r, _ := srv.src.State("climate.ready_room"); others["climate.ready_room"].State != r.State || others["climate.ready_room"].Attributes["temperature"] != 71.0 {
		t.Errorf("climate.ready_room: %+v, want all of it", others["climate.ready_room"])
	}
	before := srv.sliderPrint("ex", "bridge-slider0", sl)
	srv.src.CallService("climate", "set_temperature", map[string]any{"temperature": 72.0}, map[string]any{"entity_id": "climate.bridge"})
	if srv.sliderPrint("ex", "bridge-slider0", sl) != before {
		t.Error("a change to an attribute it doesn't read changes what it is drawn with")
	}
}

// A slider whose entity is a template is drawn with the entity it names,
// follows it as its mirror, and a move sets the entity it was drawn with:
// one its template named lately, not any a request names.
func TestSliderTemplatedEntity(t *testing.T) {
	st, err := site.Parse("site.yaml", []byte(`
pages:
  - path: bridge
    title: Bridge
    columns:
      - - type: slider
          entity: "light.{states.input_text.room.state}"
          preset: pills-basic
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("ex", "site.yaml", st)
	h := srv.Handler()
	for _, l := range []string{"light.bridge", "light.galley", "light.sickbay"} {
		srv.src.CallService("light", "turn_off", nil, map[string]any{"entity_id": l})
	}
	setText(srv, "input_text.room", "bridge")
	sl := exIndex(srv).sliderByID["bridge-slider0"]
	if ids := exIndex(srv).slidersByEnt[sl.Entity]; len(ids) != 1 {
		t.Errorf("the mirror's sliders: %v", ids)
	}
	mustContain(t, get(t, h, "/ex/_/cells/bridge-slider0?w=400&h=60", nil),
		`hx-post="_/slider/bridge-slider0?e=light.bridge"`)

	setText(srv, "input_text.room", "galley")
	brightness := func(id string) any {
		st, _ := srv.src.State(id)
		return st.Attributes["brightness"]
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, sliderPost("bridge-slider0?e=light.bridge", url.Values{"v": {"20"}, "w": {"400"}, "h": {"60"}}))
	if rr.Code != http.StatusOK || brightness("light.bridge") != 51.0 || brightness("light.galley") != nil {
		t.Errorf("a move from the slider drawn before: %d, bridge %v, galley %v", rr.Code, brightness("light.bridge"), brightness("light.galley"))
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, sliderPost("bridge-slider0?e=light.sickbay", url.Values{"v": {"40"}, "w": {"400"}, "h": {"60"}}))
	if rr.Code != http.StatusOK || brightness("light.galley") != 102.0 || brightness("light.sickbay") != nil {
		t.Errorf("a move naming an entity never drawn: %d, galley %v, sickbay %v", rr.Code, brightness("light.galley"), brightness("light.sickbay"))
	}
}
