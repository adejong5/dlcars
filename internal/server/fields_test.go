package server

import (
	"context"
	"fmt"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// setText sets a helper's state, and runs the templates it changes.
func setText(srv *Server, id, v string) {
	srv.src.CallService("input_text", "set_value", map[string]any{"value": v}, map[string]any{"entity_id": id})
	srv.tpl.Settle()
}

// warningsOf are site t's warnings in the Core.
func warningsOf(srv *Server) []string {
	for _, st := range srv.siteList() {
		if st.Name == "t" {
			return st.Warnings
		}
	}
	return nil
}

// An item's templated settings show their results: on the page when it
// loads, and on its stream when they change. A result that isn't what
// the setting takes keeps the last good one and shows in the Core.
func TestItemTemplateResults(t *testing.T) {
	srv := themeServer(t, "", `
pages:
  - path: a
    title: A
    columns: [[
      { type: cells, items: [{ entity: sensor.x, name: "[[[ return states['input_text.label'].state ]]]" }] },
      { type: bars, items: [{ entity: input_text.level, max: "{states.input_text.top.state}", color: "{states.input_text.hue.state}" }] } ]]
`)
	srv.src.CallService("input_text", "set_value", map[string]any{"value": "Warp core"}, map[string]any{"entity_id": "input_text.label"})
	setText(srv, "input_text.top", "200")
	setText(srv, "input_text.level", "100")
	setText(srv, "input_text.hue", "red")

	body := serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	mustContain(t, body, "Warp core")
	ix, _ := srv.siteIndex("t")
	bar := srv.renderElem(ix.elemByID["a-1"]).Bar
	if bar.Frac != 0.5 || bar.Color != "var(--red)" {
		t.Errorf("bar %+v, want half full and red", bar)
	}

	// A new result redraws the element: its result's state maps to it.
	cell := ix.elemByID["a-0"]
	id := tpl.ID(cell.Elem.Fields["name"])
	if got := ix.elemsByEntity[id]; len(got) != 1 || got[0].ID != "a-0" {
		t.Fatalf("the name's result maps to %v", got)
	}
	setText(srv, "input_text.label", "Impulse")
	if got := srv.renderElem(cell).Tile.Label; got != "Impulse" {
		t.Errorf("label %q after the change", got)
	}

	// A color that isn't one: the last good one, and a warning.
	setText(srv, "input_text.hue", "red; background: url(x)")
	if got := srv.renderElem(ix.elemByID["a-1"]).Bar.Color; got != "var(--red)" {
		t.Errorf("color %q after a bad result, want the last good", got)
	}
	waitWarning(t, srv, `color: the template gave "red; background: url(x)" is not a color`)
	setText(srv, "input_text.hue", "blue")
	srv.renderElem(ix.elemByID["a-1"])
	waitWarning(t, srv, "")
}

// waitWarning waits for the site's one warning to contain want, or for
// none when want is "".
func waitWarning(t *testing.T, srv *Server, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		w := warningsOf(srv)
		if want == "" && len(w) == 0 || want != "" && len(w) == 1 && strings.Contains(w[0], want) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("warnings %v, want %q", w, want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A control's templated name, lit state and color show on its buttons,
// and a press is decided by the lit state the template gives.
func TestControlTemplateResults(t *testing.T) {
	srv := themeServer(t, "", `
controls:
  lamp:
    name: "{states.input_text.lamp_name.state}"
    entity: light.lamp
    state_classification: { active: "[[[ return states['input_text.lit'].state === 'yes' ]]]" }
    color: "{states.input_text.lamp_color.state}"
pages:
  - path: a
    title: A
    quick_actions: [lamp]
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`)
	setText(srv, "input_text.lamp_name", "Reading")
	setText(srv, "input_text.lit", "yes")
	setText(srv, "input_text.lamp_color", "orange")
	ix, _ := srv.siteIndex("t")
	c := ix.controlByID["lamp"]
	tv := srv.toggleView(c, c.Look, 0)
	if tv.Label != "Reading" || !tv.On || !strings.Contains(tv.Colors, "var(--orange)") {
		t.Errorf("toggle %+v", tv)
	}
	setText(srv, "input_text.lit", "no")
	if srv.toggleView(c, c.Look, 0).On {
		t.Error("lit after the template gave false")
	}
	for _, f := range c.Fields {
		if got := ix.controlsByEnt[tpl.ID(f)]; len(got) != 1 {
			t.Errorf("%s's result maps to %d controls", f.Source, len(got))
		}
	}
}

// A Jinja2 template Home Assistant can't render shows its text in a
// setting of text, and its failure in the Core.
func TestJinjaTextWithout(t *testing.T) {
	srv := themeServer(t, "", `
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x, name: "{{ now() }}" }] }]]
`)
	srv.tpl.Settle()
	body := serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	mustContain(t, body, "{{ now() }}")
	waitWarning(t, srv, "Jinja2 templates need Home Assistant")
}

// A template's new result reaches an open page on its stream, as the
// element it is written in.
func TestTemplateResultStreamed(t *testing.T) {
	srv := themeServer(t, "", `
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x, name: "{states.input_text.label.state}" }] }]]
`)
	setText(srv, "input_text.label", "Warp core")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close) // after the stream's, which ends it
	events := themeStream(t, ts, "a", srv.pageTheme(context.Background(), "t", "a"), 10*time.Second)
	time.Sleep(50 * time.Millisecond) // the stream subscribes
	srv.src.CallService("input_text", "set_value", map[string]any{"value": "Impulse"}, map[string]any{"entity_id": "input_text.label"})
	for ev := range events {
		if ev == "a-0" {
			return
		}
	}
	t.Fatal("the stream sent no new name")
}

// An item whose template reads its own entity is sent once for a change,
// with the change and the template's new result together, not first
// with the template's old result.
func TestTemplateChangeSentOnce(t *testing.T) {
	srv := themeServer(t, "", `
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [
      { entity: input_text.label, name: "[[[ return entity.state + ' W' ]]]" },
      { entity: input_text.level, name: "[[[ return Number(entity.state) > 100 ? 'High' : 'Low' ]]]" },
      { entity: zone.deck, name: "[[[ return entity.state + ' aboard' ]]]" } ] }]]
`)
	setText(srv, "input_text.label", "5")
	setText(srv, "input_text.level", "5")
	setText(srv, "zone.deck", "5")
	srv.tpl.Settle()
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	events := themeStream(t, ts, "a", srv.pageTheme(context.Background(), "t", "a"), 10*time.Second)
	time.Sleep(50 * time.Millisecond) // the stream subscribes
	// zone.deck sorts after the results' tpl.…: a pass with its change
	// and its result's draws it once.
	for i := range 10 {
		v := fmt.Sprint(10 + i)
		srv.src.CallService("input_text", "set_value", map[string]any{"value": v}, map[string]any{"entity_id": "input_text.label"})
		srv.src.CallService("input_text", "set_value", map[string]any{"value": v}, map[string]any{"entity_id": "zone.deck"})
		n := map[string]int{}
		quiet := time.After(300 * time.Millisecond)
	count:
		for {
			select {
			case ev := <-events:
				n[ev]++
			case <-quiet:
				break count
			}
		}
		if n["a-0"] != 1 || n["a-2"] != 1 {
			t.Fatalf("change %d: the items were sent %v, want a-0 and a-2 once", i, n)
		}
		ix, _ := srv.siteIndex("t")
		if got := srv.renderElem(ix.elemByID["a-0"]).Tile.Label; got != v+" W" {
			t.Errorf("change %d: label %q", i, got)
		}
		if i < 5 { // and as the resolver runs it first
			srv.tpl.Settle()
		}
	}
	// A change that leaves the result as it was: the item is sent, once
	// its template has run, for its new state.
	setText(srv, "input_text.level", "6")
	select {
	case ev := <-events:
		if ev != "a-1" {
			t.Errorf("sent %q, want a-1", ev)
		}
	case <-time.After(time.Second):
		t.Error("an item whose result stayed as it was wasn't sent")
	}
}

// A page waits for its own items' templates, every control's and the
// overlay's texts, not another page's.
func TestPageTemplates(t *testing.T) {
	srv := themeServer(t, "", `
alert_overlay:
  alert_button: { text: { sub_text: { content: "{states.input_text.sub.state}" } } }
controls:
  lamp: { name: "{states.input_text.lamp.state}", entity: light.bridge }
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x, name: "{states.input_text.a.state}" }] }]]
  - path: b
    title: B
    columns: [[{ type: cascade, items: [{ entity: sensor.x, name: "{states.input_text.b.state}" }] }]]
`)
	ix, _ := srv.siteIndex("t")
	id := func(src string) string {
		for k, tp := range ix.fieldTpls {
			if tp.Source == src {
				return k
			}
		}
		for k, tp := range ix.overlayTexts {
			if tp.Source == src {
				return k
			}
		}
		t.Fatalf("no template %q", src)
		return ""
	}
	a, b := id("{states.input_text.a.state}"), id("{states.input_text.b.state}")
	lamp, sub := id("{states.input_text.lamp.state}"), id("{states.input_text.sub.state}")
	for page, want := range map[string][]string{"a": {a, lamp, sub}, "b": {b, lamp, sub}} {
		slices.Sort(want)
		if got := ix.pageTpls[page]; !slices.Equal(got, want) {
			t.Errorf("page %s waits for %v, want %v", page, got, want)
		}
	}
}

// One template, two items: one can use its result and one can't. The
// Core shows the one that can't however they are drawn, in turn.
func TestSharedTemplateProblem(t *testing.T) {
	srv := themeServer(t, "", `
presets:
  top: { max: "{states.input_text.top.state}" }
pages:
  - path: a
    title: A
    columns: [[{ type: meters, items: [{ entity: sensor.x, preset: top }, { entity: sensor.x, preset: top, min: 500 }] }]]
`)
	setText(srv, "input_text.top", "200")
	ix, _ := srv.siteIndex("t")
	id := tpl.ID(ix.elemByID["a-0"].Elem.Fields["max"])
	for _, el := range []string{"a-1", "a-0", "a-1", "a-0"} {
		srv.renderElem(ix.elemByID[el])
		if srv.fieldWhy(id) == "" {
			t.Fatalf("after drawing %s, no problem", el)
		}
	}
	waitWarning(t, srv, "don't make an item")
}

// stateOf is an entity's state in the server's source.
func stateOf(srv *Server, id string) string {
	st, _ := srv.src.State(id)
	return st.State
}

// A control whose entity is a template shows the entity it names, and a
// press acts on the one its button was drawn with: one its template named
// lately, not any a request names.
func TestTemplatedEntityPress(t *testing.T) {
	srv := themeServer(t, "", `
controls:
  lamp: { name: Lamp, entity: "light.{states.input_text.room.state}" }
pages:
  - path: a
    title: A
    quick_actions: [lamp]
    columns: [[{ type: cells, items: [{ entity: "sensor.{states.input_text.room.state}_temp" }] }]]
`)
	for _, l := range []string{"light.bridge", "light.galley", "light.sickbay"} {
		srv.src.CallService("light", "turn_off", nil, map[string]any{"entity_id": l})
	}
	setText(srv, "input_text.room", "bridge")
	ix, _ := srv.siteIndex("t")
	c := ix.controlByID["lamp"]
	tv := srv.toggleView(c, c.Look, 0)
	if tv.Entity != "light.bridge" || tv.On {
		t.Fatalf("toggle %+v, want light.bridge, off", tv)
	}
	body := serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	mustContain(t, body, `hx-post="_/action/lamp?look=0&amp;e=light.bridge"`)

	serve(t, srv, htmxPost("/t/_/action/lamp?look=0&e=light.bridge"))
	if stateOf(srv, "light.bridge") != "on" {
		t.Fatal("the press didn't turn on the entity drawn")
	}
	srv.tpl.Settle()
	if !srv.toggleView(c, c.Look, 0).On {
		t.Error("the button isn't lit with its entity on")
	}

	// The template names another: a press from a button drawn before acts
	// on the one drawn; one naming an entity never drawn, on the one now.
	setText(srv, "input_text.room", "galley")
	serve(t, srv, htmxPost("/t/_/action/lamp?look=0&e=light.bridge"))
	if stateOf(srv, "light.bridge") != "off" || stateOf(srv, "light.galley") != "off" {
		t.Errorf("a press from the button drawn before: bridge %s, galley %s; want the bridge toggled", stateOf(srv, "light.bridge"), stateOf(srv, "light.galley"))
	}
	serve(t, srv, htmxPost("/t/_/action/lamp?look=0&e=light.sickbay"))
	if stateOf(srv, "light.sickbay") != "off" || stateOf(srv, "light.galley") != "on" {
		t.Errorf("a press naming an entity never drawn: sickbay %s, galley %s; want the galley toggled", stateOf(srv, "light.sickbay"), stateOf(srv, "light.galley"))
	}

	// The item shows its mirror, which its stream follows as an entity.
	cell := ix.elemByID["a-0"]
	if !strings.HasPrefix(cell.Elem.Entity, "tpl.entity_") || len(ix.elemsByEntity[cell.Elem.Entity]) != 1 {
		t.Errorf("item entity %q maps to %v", cell.Elem.Entity, ix.elemsByEntity[cell.Elem.Entity])
	}
	if got := ix.slotTpls[slotKey("e", "a-0")]; !slices.Contains(got, cell.Elem.Entity) {
		t.Errorf("the item's slot waits for %v, not its mirror", got)
	}
}

// A perform-action's templates are worked out at the press, with the
// states as they are; a result that isn't what it takes presses nothing.
func TestCallTemplatePress(t *testing.T) {
	srv := themeServer(t, "", `
controls:
  note:
    name: Note
    entity: input_text.note
    tap_action:
      action: perform-action
      perform_action: "{states.input_text.act.state}"
      target: { entity_id: input_text.note }
      data: { value: "[[[ return states['input_text.src'].state + '!' ]]]" }
pages:
  - path: a
    title: A
    quick_actions: [note]
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`)
	setText(srv, "input_text.act", "input_text.set_value")
	setText(srv, "input_text.src", "hello")
	serve(t, srv, htmxPost("/t/_/action/note?look=0"))
	if got := stateOf(srv, "input_text.note"); got != "hello!" {
		t.Errorf("note %q, want hello!", got)
	}
	setText(srv, "input_text.src", "again")
	serve(t, srv, htmxPost("/t/_/action/note?look=0"))
	if got := stateOf(srv, "input_text.note"); got != "again!" {
		t.Errorf("note %q, want again!", got)
	}

	// A press right after a change waits for the run it makes.
	for _, v := range []string{"one", "two", "three"} {
		srv.src.CallService("input_text", "set_value", map[string]any{"value": v}, map[string]any{"entity_id": "input_text.src"})
		serve(t, srv, htmxPost("/t/_/action/note?look=0"))
		if got := stateOf(srv, "input_text.note"); got != v+"!" {
			t.Errorf("a press right after the change: note %q, want %s!", got, v)
		}
	}

	setText(srv, "input_text.act", "nothing")
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, htmxPost("/t/_/action/note?look=0"))
	if rr.Code != 409 || stateOf(srv, "input_text.note") != "three!" {
		t.Errorf("a bad perform_action: %d, note %q", rr.Code, stateOf(srv, "input_text.note"))
	}
}

// A slider is drawn with its templates' results, its Jinja2 text's
// rendered (here by the mock), and redrawn when they change.
func TestSliderTemplates(t *testing.T) {
	srv := themeServer(t, "", `
pages:
  - path: a
    title: A
    columns:
      - - type: slider
          entity: light.bridge
          control: { min: "{states.input_text.lo.state}", max: 100 }
          text: { name: { content: "{{ states('input_text.lo') }}" } }
`)
	setText(srv, "input_text.lo", "20")
	ix, _ := srv.siteIndex("t")
	sl := ix.sliderByID["a-slider0"]
	min := func() any {
		cfg := srv.sliderConfig("a-slider0", sl)
		if c, _ := cfg["text"].(map[string]any)["name"].(map[string]any)["content"].(string); c == "" || strings.Contains(c, "{{") {
			t.Errorf("the Jinja2 text is drawn as %q", c)
		}
		return cfg["control"].(map[string]any)["min"]
	}
	if got := min(); got != 20.0 {
		t.Errorf("min: %v", got)
	}
	for _, tid := range sliderTpls(sl) {
		if !slices.Contains(ix.slidersByEnt[tid], "a-slider0") {
			t.Errorf("a result %s doesn't redraw the slider", tid)
		}
	}
	before := srv.sliderPrint("t", "a-slider0", sl)
	setText(srv, "input_text.lo", "30")
	if got := min(); got != 30.0 {
		t.Errorf("min after the change: %v", got)
	}
	if srv.sliderPrint("t", "a-slider0", sl) == before {
		t.Error("a new result leaves the slider's print as it was")
	}
	setText(srv, "input_text.lo", "100")
	if got := min(); got != nil {
		t.Errorf("min equal to max: %v", got)
	}
	waitWarning(t, srv, "min and max")
}

// A chart is drawn with its templates' results, its templated source's
// entity the one its template names, and redrawn on its stream when they
// change. A chart over time is redrawn at once only when its entity's
// template names another; its other results show at its next timed redraw.
func TestChartTemplates(t *testing.T) {
	srv := themeServer(t, "", `
pages:
  - path: a
    title: A
    columns:
      - - type: chart
          style: { thresholds: [{ value: "{states.input_text.limit.state}" }] }
          sources: [{ entity: "sensor.{states.input_text.which.state}", name: "{states.input_text.label.state}" }, { entity: sensor.demo_temperature, name: OTHER }]
`)
	setText(srv, "input_text.which", "demo_temperature")
	setText(srv, "input_text.label", "HULL")
	setText(srv, "input_text.limit", "70")
	ix, _ := srv.siteIndex("t")
	cf, ok := ix.chartTpls["a-chart0"]
	if !ok {
		t.Fatal("the chart's templates aren't indexed")
	}
	for _, tid := range cf.Redraw {
		if !slices.Contains(ix.chartsByEnt[tid], "a-chart0") {
			t.Errorf("a result %s doesn't redraw the chart", tid)
		}
	}
	mirror := ix.chartByID["a-chart0"].Series[0].Entity
	if !site.IsMirror(mirror) || !slices.Contains(cf.IDs, mirror) {
		t.Fatalf("source entity %q, ids %v", mirror, cf.IDs)
	}
	if slices.Contains(ix.chartsByEnt[mirror], "a-chart0") {
		t.Error("the chart of history is redrawn on its mirror")
	}
	if len(cf.Redraw) != 1 || cf.Redraw[0] != tpl.ID(*ix.chartTpls["a-chart0"].Elems[0].EntityTpl.Of) {
		t.Errorf("redrawn on %v, not only its entity's template", cf.Redraw)
	}
	sp, before := srv.resolveChart(context.Background(), "a-chart0", ix.chartByID["a-chart0"], cf)
	if s := sp.Series[0]; s.Entity != "sensor.demo_temperature" || s.Label != "HULL" || sp.Thresholds[0].Value != 70 {
		t.Errorf("resolved: %+v, %+v", s, sp.Thresholds)
	}
	setText(srv, "input_text.label", "WARP")
	if sp, after := srv.resolveChart(context.Background(), "a-chart0", ix.chartByID["a-chart0"], cf); after == before || sp.Series[0].Label != "WARP" {
		t.Errorf("a new result: label %q, results %q then %q", sp.Series[0].Label, before, after)
	}
	setText(srv, "input_text.label", "HULL")
	if ix.chartByID["a-chart0"].Series[0].Entity == "sensor.demo_temperature" {
		t.Error("resolving changed the site's chart")
	}
	body := serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	mustContain(t, body, "sse:a-chart0")
	svg := serve(t, srv, httptest.NewRequest("GET", "/t/_/cells/a-chart0?w=400&h=200", nil)).Body.String()
	mustContain(t, svg, "HULL")
}

// The alert overlay's settings take their templates' results when it is
// drawn; one its setting can't take shows in the Core.
func TestOverlayTemplates(t *testing.T) {
	srv := themeServer(t, "", `
alert_overlay:
  display: "{states.input_text.display.state}"
  band: { height: "{states.input_text.height.state}" }
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`)
	setText(srv, "input_text.display", "band")
	setText(srv, "input_text.height", "48px")
	ix, _ := srv.siteIndex("t")
	l := srv.resolveOverlay(ix.site.Overlay.For("red_alert"), "red_alert")
	if l.Display != "band" || l.BandHeight != 48 {
		t.Errorf("resolved: %+v", l)
	}
	setText(srv, "input_text.display", "sideways")
	if l := srv.resolveOverlay(ix.site.Overlay.For("red_alert"), "red_alert"); l.Display != "overlay" {
		t.Errorf("display %q from a result it can't take", l.Display)
	}
	waitWarning(t, srv, "use overlay or band")
}

// A Jinja2 template Home Assistant can't render shows its own text in a
// setting of text, and dims what shows it; one it renders doesn't. The
// Core says why.
func TestJinjaWaiting(t *testing.T) {
	srv := themeServer(t, "", `
controls:
  lamp: { name: "{{ states('input_text.room') | upper }}", entity: light.bridge }
pages:
  - path: a
    title: A
    quick_actions: [lamp]
    columns:
      - - type: cells
          items:
            - { entity: sensor.demo_temperature, name: "{{ states('input_text.room') | upper }}" }
            - { entity: sensor.demo_temperature, name: "{{ states('input_text.room') }}" }
        - type: cascade
          items:
            - { entity: sensor.demo_temperature, unit: "{{ states('input_text.room') | upper }}" }
            - { entity: sensor.demo_humidity }
`)
	setText(srv, "input_text.room", "bridge")
	body := serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	if n := strings.Count(body, `class="tpl-wait"`); n != 1 {
		t.Errorf("%d cells dimmed, want the one Home Assistant can't render", n)
	}
	mustContain(t, body, "{{ states(&#39;input_text.room&#39;) | upper }}")
	mustContain(t, body, ">bridge<")
	if n := strings.Count(body, " tpl-waiting\""); n != 2 {
		t.Errorf("%d buttons and cascade cells dimmed, want the control and one cell", n)
	}
	if !regexp.MustCompile(`class="cg-\d tpl-waiting"`).MatchString(body) {
		t.Error("the cascade cell isn't dimmed")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !slices.ContainsFunc(warningsOf(srv), func(w string) bool { return strings.Contains(w, "the template's own text, dimmed") }) {
		if time.Now().After(deadline) {
			t.Fatalf("warnings %v", warningsOf(srv))
		}
		time.Sleep(5 * time.Millisecond)
	}
}
