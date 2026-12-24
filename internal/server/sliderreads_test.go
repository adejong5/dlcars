package server

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

// A slider learns entities once each, up to sliderReadsMax, both ways round;
// a learn leaves an earlier snapshot as it was, and a site's reload forgets
// its own.
func TestSliderReads(t *testing.T) {
	var r sliderReads
	if got, _ := r.learn("a", "s1", []string{"sensor.y", "sensor.x", "sensor.x"}, nil); !slices.Equal(got, []string{"sensor.y", "sensor.x"}) {
		t.Errorf("learned %v", got)
	}
	before := r.snap.Load()
	if got, _ := r.learn("a", "s1", []string{"sensor.x", "sensor.z"}, nil); !slices.Equal(got, []string{"sensor.z"}) {
		t.Errorf("learned again %v, want sensor.z alone", got)
	}
	if got := before.bySlider["a"]["s1"]; len(got) != 2 {
		t.Errorf("the earlier snapshot changed: %v", got)
	}
	r.learn("a", "s2", []string{"sensor.x"}, nil)
	r.learn("b", "s1", []string{"sensor.x"}, nil)
	if got := r.of("a", "s1"); !slices.Equal(got, []string{"sensor.x", "sensor.y", "sensor.z"}) {
		t.Errorf("of: %v", got)
	}
	if got := r.sliders("a", "sensor.x"); !slices.Equal(got, []string{"s1", "s2"}) {
		t.Errorf("sliders: %v", got)
	}
	var many []string
	for i := range 2 * sliderReadsMax {
		many = append(many, fmt.Sprintf("sensor.n%d", i))
	}
	r.learn("a", "s3", many, nil)
	if n := len(r.of("a", "s3")); n != sliderReadsMax {
		t.Errorf("%d learned, want at most %d", n, sliderReadsMax)
	}

	// What drawings read of a learned entity: unknown until one was given
	// it, then the union; more than was known is reported, and an entity
	// it didn't learn is left alone.
	if _, ok := r.read("a", "s1", "sensor.x"); ok {
		t.Error("a read known before a drawing was given the entity")
	}
	if _, grown := r.learn("a", "s1", nil, map[string]site.SliderRead{"sensor.x": {State: true}, "sensor.other": {All: true}}); grown {
		t.Error("the first read known counts as more than was given")
	}
	if _, ok := r.read("a", "s1", "sensor.other"); ok {
		t.Error("a read kept for an entity it didn't learn")
	}
	if _, grown := r.learn("a", "s1", nil, map[string]site.SliderRead{"sensor.x": {State: true}}); grown {
		t.Error("the same read counts as more")
	}
	if _, grown := r.learn("a", "s1", nil, map[string]site.SliderRead{"sensor.x": {Attributes: []string{"unit"}}}); !grown {
		t.Error("an attribute it wasn't given doesn't count as more")
	}
	if rd, _ := r.read("a", "s1", "sensor.x"); !rd.State || !slices.Equal(rd.Attributes, []string{"unit"}) {
		t.Errorf("read %+v, want its state and unit", rd)
	}

	r.learn("a", "s2", []string{"sensor.x", "sensor.y"}, nil)
	r.forget("a", func(slider string) bool { return slider == "s1" })
	if r.of("a", "s1") != nil || !slices.Equal(r.sliders("a", "sensor.x"), []string{"s2"}) || len(r.of("a", "s2")) != 2 {
		t.Errorf("after forgetting a's s1: s1 %v, s2 %v, sensor.x's %v", r.of("a", "s1"), r.of("a", "s2"), r.sliders("a", "sensor.x"))
	}
	r.forget("a", nil)
	if r.of("a", "s1") != nil || r.sliders("a", "sensor.x") != nil || len(r.of("b", "s1")) != 1 {
		t.Errorf("after forgetting a: a %v, b %v", r.of("a", "s1"), r.of("b", "s1"))
	}
}

// A slider whose template builds an entity's id is drawn with that entity
// the first time (in mock mode, with a value on its track), reads it from
// then on, and is redrawn when it changes; a reload that changes its page
// forgets it.
func TestSliderBuiltID(t *testing.T) {
	const file = `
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
              - { value: "[[[ const room = 'demo'; return states['input_number.' + room + '_target'].state ]]]", color: "#00ff00" }
`
	st, err := site.Parse("site.yaml", []byte(file))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("ex", "site.yaml", st)
	if ids := exIndex(srv).slidersByEnt["input_number.demo_target"]; len(ids) != 0 {
		t.Fatalf("the site file names it: %v", ids)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	mustContain(t, get(t, srv.Handler(), "/ex/_/cells/bridge-slider0?w=400&h=90", nil), `fill="#00ff00" data-lcards-role="range-marker"`)
	if got := srv.sliderReads.of("ex", "bridge-slider0"); !slices.Equal(got, []string{"input_number.demo_target"}) {
		t.Errorf("learned %v, want input_number.demo_target alone", got)
	}
	if rd, ok := srv.sliderReads.read("ex", "bridge-slider0", "input_number.demo_target"); !ok || !rd.State || rd.All || len(rd.Attributes) != 0 {
		t.Errorf("read of it %+v (known %v), want its state alone", rd, ok)
	}
	// The next console's request carries it, and finds the drawing kept.
	get(t, srv.Handler(), "/ex/_/cells/bridge-slider0?w=400&h=90", nil)
	if n := srv.sliderDrawings.draws.Load(); n != 1 {
		t.Errorf("%d drawings made for two consoles, want 1", n)
	}
	target, _ := srv.src.State("input_number.demo_target")
	if f, err := strconv.ParseFloat(target.State, 64); err != nil || f < 50 || f > 90 {
		t.Errorf("mock target %q, want a number from 50 to 90", target.State)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/ex/_/sse?boot="+render.BootID()+"&page=bridge&theme=", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // ": connected"
	srv.src.CallService("input_number", "set_value", map[string]any{"value": 61.0}, map[string]any{"entity_id": "input_number.demo_target"})
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatal("no redraw for the entity it learned")
		}
		if ev, ok := strings.CutPrefix(strings.TrimSpace(line), "event: "); ok {
			if ev != "bridge-slider0" {
				t.Errorf("event %q, want the slider's redraw", ev)
			}
			break
		}
	}

	// The same page again keeps what it learned; a changed one forgets it.
	same, err := site.Parse("site.yaml", []byte(file))
	if err != nil {
		t.Fatal(err)
	}
	srv.SetSite("ex", "site.yaml", same)
	if got := srv.sliderReads.of("ex", "bridge-slider0"); len(got) != 1 {
		t.Errorf("after the same site again: %v", got)
	}
	changed, err := site.Parse("site.yaml", []byte(strings.Replace(file, "max: 90", "max: 95", 1)))
	if err != nil {
		t.Fatal(err)
	}
	srv.SetSite("ex", "site.yaml", changed)
	if got := srv.sliderReads.of("ex", "bridge-slider0"); got != nil {
		t.Errorf("after the page changed: %v", got)
	}
}

// A slider follows only what its drawings read of an entity a template
// builds the id of: a change to an attribute they don't read leaves what it
// is drawn with as it was.
func TestSliderBuiltIDRead(t *testing.T) {
	st, err := site.Parse("site.yaml", []byte(`
pages:
  - path: bridge
    title: Bridge
    columns:
      - - type: slider
          entity: sensor.demo_temperature
          preset: gauge-left-border
          control: { min: 50, max: 90 }
          text:
            name: { show: true, content: "[[[ const room = 'bridge'; return states['climate.' + room].state ]]]" }
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("ex", "site.yaml", st)
	sl := exIndex(srv).sliderByID["bridge-slider0"]
	get(t, srv.Handler(), "/ex/_/cells/bridge-slider0?w=400&h=90", nil)
	if rd, ok := srv.sliderReads.read("ex", "bridge-slider0", "climate.bridge"); !ok || !rd.State || rd.All || len(rd.Attributes) != 0 {
		t.Fatalf("read of climate.bridge %+v (known %v), want its state alone", rd, ok)
	}
	before := srv.sliderPrint("ex", "bridge-slider0", sl)
	srv.src.CallService("climate", "set_temperature", map[string]any{"temperature": 72.0}, map[string]any{"entity_id": "climate.bridge"})
	if srv.sliderPrint("ex", "bridge-slider0", sl) != before {
		t.Error("a change to an attribute it doesn't read changes what it is drawn with")
	}
}

// A drawing that didn't ask for an entity a slider learned drops it, and
// what is read of it, both ways round, freeing its place; an earlier
// snapshot is left as it was.
func TestSliderReadsKeep(t *testing.T) {
	var r sliderReads
	r.learn("a", "s1", []string{"sensor.x", "sensor.y"}, map[string]site.SliderRead{"sensor.x": {State: true}})
	r.learn("a", "s2", []string{"sensor.x"}, nil)
	before := r.snap.Load()
	if r.keep("a", "s1", []string{"sensor.y", "sensor.x"}) {
		t.Error("dropped one it asked for")
	}
	if !r.keep("a", "s1", []string{"sensor.y", "sensor.other"}) {
		t.Fatal("kept one it didn't ask for")
	}
	if got := r.of("a", "s1"); !slices.Equal(got, []string{"sensor.y"}) {
		t.Errorf("of: %v", got)
	}
	if got := r.sliders("a", "sensor.x"); !slices.Equal(got, []string{"s2"}) {
		t.Errorf("sliders of sensor.x: %v, want s2 alone", got)
	}
	if _, ok := r.read("a", "s1", "sensor.x"); ok {
		t.Error("what was read of it is kept")
	}
	if got := before.bySlider["a"]["s1"]; len(got) != 2 || len(before.byEntity["a"]["sensor.x"]) != 2 {
		t.Errorf("the earlier snapshot changed: %v", got)
	}
	r.keep("a", "s1", nil)
	if r.of("a", "s1") != nil || r.sliders("a", "sensor.y") != nil {
		t.Errorf("after a drawing that asked for none: %v", r.of("a", "s1"))
	}
}

// Past sliderReadsMax attribute names, all of an entity is read: the list
// stops growing, and only that step counts as more than it was given.
func TestSliderReadsAttributeCap(t *testing.T) {
	var r sliderReads
	r.learn("a", "s1", []string{"sensor.x"}, nil)
	grows := 0
	for i := range 3 * sliderReadsMax {
		if _, grown := r.learn("a", "s1", nil, map[string]site.SliderRead{"sensor.x": {Attributes: []string{fmt.Sprintf("a%d", i)}}}); grown {
			grows++
		}
	}
	if rd, _ := r.read("a", "s1", "sensor.x"); !rd.All || len(rd.Attributes) != 0 {
		t.Errorf("read %d attributes, all %v; want all of it", len(rd.Attributes), rd.All)
	}
	// the first name is the first read known; each of the next 31 is
	// more, and then the step to all of it
	if grows != sliderReadsMax {
		t.Errorf("more than given %d times, want %d", grows, sliderReadsMax)
	}
}

// A slider whose template builds an id from another entity's state stops
// following the old entity once the id changes.
func TestSliderBuiltIDMoves(t *testing.T) {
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
              - { value: "[[[ return states['input_number.' + states['input_select.demo_room'].state + '_target'].state ]]]", color: "#00ff00" }
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("ex", "site.yaml", st)
	room := func(r string) {
		srv.src.CallService("input_select", "select_option", map[string]any{"option": r}, map[string]any{"entity_id": "input_select.demo_room"})
		get(t, srv.Handler(), "/ex/_/cells/bridge-slider0?w=400&h=90", nil)
	}
	room("bridge")
	if got := srv.sliderReads.of("ex", "bridge-slider0"); !slices.Equal(got, []string{"input_number.bridge_target"}) {
		t.Fatalf("learned %v", got)
	}
	room("galley")
	if got := srv.sliderReads.of("ex", "bridge-slider0"); !slices.Equal(got, []string{"input_number.galley_target"}) {
		t.Errorf("after the room changed: %v, want input_number.galley_target alone", got)
	}
	if got := srv.sliderReads.sliders("ex", "input_number.bridge_target"); got != nil {
		t.Errorf("input_number.bridge_target still redraws %v", got)
	}
}
