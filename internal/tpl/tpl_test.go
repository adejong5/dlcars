package tpl

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
)

// states is a source of the states it is given, and no others.
type states struct{ *ha.Store }

func (s states) State(id string) (ha.State, bool)                                 { return s.Get(id) }
func (s states) CallService(string, string, map[string]any, map[string]any) error { return nil }

func newStates(kv ...string) states {
	s := states{ha.NewStore()}
	for i := 0; i+1 < len(kv); i += 2 {
		s.Set(ha.State{EntityID: kv[i], State: kv[i+1]})
	}
	return s
}

func newResolver(t *testing.T, src ha.Source) *Resolver {
	t.Helper()
	r := New(src, slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(r.Close)
	return r
}

// js is a JavaScript template.
func js(code string) site.Template {
	return site.Template{Syntax: site.SyntaxJS, Source: code, Line: 1}
}

// get is a template's result, once it has run.
func get(t *testing.T, r *Resolver, tp site.Template) ha.State {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	st, ok := r.Get(ctx, ID(tp))
	if !ok {
		t.Fatalf("%s: no result", tp.Source)
	}
	return st
}

// until waits for a template's result to be want.
func until(t *testing.T, r *Resolver, tp site.Template, want string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, _ := r.Source().State(ID(tp))
		if st.State == want && Error(st) == "" {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: %q (error %q), want %q", tp.Source, st.State, Error(st), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// settle waits until no template is due, so the run count is final.
func settle(r *Resolver) {
	for range 100 {
		time.Sleep(10 * time.Millisecond)
		r.mu.Lock()
		n := 0
		for _, d := range r.due {
			if !d.After(time.Now().Add(time.Second)) {
				n++
			}
		}
		r.mu.Unlock()
		if n == 0 {
			time.Sleep(20 * time.Millisecond)
			return
		}
	}
}

// A template that builds an id follows the entity it names now, and only
// that: a change to the room it named before runs it no more.
func TestBuiltID(t *testing.T) {
	src := newStates("input_select.room", "bridge", "sensor.bridge_temp", "20", "sensor.galley_temp", "25")
	r := newResolver(t, src)
	tp := js("return states['sensor.' + states['input_select.room'].state + '_temp'].state")
	r.SetSite("a", []site.Template{tp})
	if got := get(t, r, tp).State; got != "20" {
		t.Fatalf("got %q, want 20", got)
	}
	src.Set(ha.State{EntityID: "sensor.bridge_temp", State: "21"})
	until(t, r, tp, "21")
	src.Set(ha.State{EntityID: "input_select.room", State: "galley"})
	until(t, r, tp, "25")
	settle(r)
	n := r.made.Load()
	src.Set(ha.State{EntityID: "sensor.bridge_temp", State: "22"})
	settle(r)
	if r.made.Load() != n {
		t.Error("the room it named before still runs it")
	}
}

// A change to what a template didn't read runs it no more: an attribute
// it didn't read; one it read does.
func TestReadParts(t *testing.T) {
	src := newStates()
	src.Set(ha.State{EntityID: "climate.bridge", State: "heat", Attributes: map[string]any{"temperature": 70, "current_temperature": 68}})
	r := newResolver(t, src)
	tp := js("return states['climate.bridge'].attributes.temperature")
	r.SetSite("a", []site.Template{tp})
	if got := get(t, r, tp).State; got != "70" {
		t.Fatalf("got %q", got)
	}
	settle(r)
	n := r.made.Load()
	src.Set(ha.State{EntityID: "climate.bridge", State: "heat", Attributes: map[string]any{"temperature": 70, "current_temperature": 69}})
	settle(r)
	if r.made.Load() != n {
		t.Error("an attribute it didn't read ran it")
	}
	src.Set(ha.State{EntityID: "climate.bridge", State: "cool", Attributes: map[string]any{"temperature": 72, "current_temperature": 69}})
	until(t, r, tp, "72")
}

// An entity a template asked for that Home Assistant didn't have runs it
// when it comes.
func TestMissingComes(t *testing.T) {
	src := newStates()
	r := newResolver(t, src)
	tp := js("const s = states['input_select.later']; return s ? s.state : 'none'")
	r.SetSite("a", []site.Template{tp})
	if got := get(t, r, tp).State; got != "none" {
		t.Fatalf("got %q", got)
	}
	src.Set(ha.State{EntityID: "input_select.later", State: "here"})
	until(t, r, tp, "here")
}

// A template that fails keeps the value it gave last and says why; it
// gives one again once it can.
func TestErrorKeepsValue(t *testing.T) {
	src := newStates("input_text.x", "a")
	r := newResolver(t, src)
	tp := js("if (states['input_text.x'].state === 'bad') throw new Error('no good'); return states['input_text.x'].state")
	r.SetSite("a", []site.Template{tp})
	get(t, r, tp)
	src.Set(ha.State{EntityID: "input_text.x", State: "bad"})
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, _ := r.Source().State(ID(tp))
		if Error(st) != "" {
			if st.State != "a" || !strings.Contains(Error(st), "no good") {
				t.Fatalf("failed: %q, %q", st.State, Error(st))
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no error")
		}
		time.Sleep(5 * time.Millisecond)
	}
	src.Set(ha.State{EntityID: "input_text.x", State: "b"})
	until(t, r, tp, "b")
}

// A template that runs past its time limit rests: changes don't run it
// until the rest is over.
func TestTimeoutRests(t *testing.T) {
	src := newStates("input_text.x", "a")
	r := newResolver(t, src)
	r.Rest = time.Hour
	tp := js("if (states['input_text.x'].state === 'loop') for (;;); return states['input_text.x'].state")
	r.SetSite("a", []site.Template{tp})
	get(t, r, tp)
	src.Set(ha.State{EntityID: "input_text.x", State: "loop"})
	deadline := time.Now().Add(10 * time.Second)
	for {
		st, _ := r.Source().State(ID(tp))
		if strings.Contains(Error(st), "time limit") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no time-limit error: %q", Error(st))
		}
		time.Sleep(20 * time.Millisecond)
	}
	settle(r)
	n := r.made.Load()
	src.Set(ha.State{EntityID: "input_text.x", State: "b"})
	settle(r)
	if r.made.Load() != n {
		t.Error("ran while resting")
	}
}

// Tokens give the raw state, an attribute, or the entity's own; text
// around them stays.
func TestTokens(t *testing.T) {
	src := newStates()
	src.Set(ha.State{EntityID: "sensor.demo", State: "21.5", Attributes: map[string]any{"unit_of_measurement": "°C", "friendly_name": "Demo"}})
	src.Set(ha.State{EntityID: "input_select.shade", State: "blue"})
	r := newResolver(t, src)
	a := site.Template{Syntax: site.SyntaxToken, Source: "nemesis-{states.input_select.shade.state}"}
	b := site.Template{Syntax: site.SyntaxToken, Source: "{entity.name}: {entity.state} {states.sensor.demo.attributes.unit_of_measurement}", Entity: "sensor.demo"}
	r.SetSite("a", []site.Template{a, b})
	if got := get(t, r, a).State; got != "nemesis-blue" {
		t.Errorf("a: %q", got)
	}
	if got := get(t, r, b).State; got != "Demo: 21.5 °C" {
		t.Errorf("b: %q", got)
	}
	src.Set(ha.State{EntityID: "input_select.shade", State: "red"})
	until(t, r, a, "nemesis-red")
}

// What a template reads that needs following beyond its states: listing
// every state, and the clock.
func TestEveryAndTime(t *testing.T) {
	src := newStates("light.a", "on", "light.b", "off")
	r := newResolver(t, src)
	r.Every = 0
	every := js("return Object.keys(states).filter(k => states[k].state === 'on').length")
	clock := js("return new Date().getFullYear() > 2000 ? 'now' : 'then'")
	fixed := js("return new Date(0).getTime()")
	r.SetSite("a", []site.Template{every, clock, fixed})
	if got := get(t, r, every).State; got != "1" {
		t.Fatalf("every: %q", got)
	}
	get(t, r, clock)
	get(t, r, fixed)
	r.mu.Lock()
	if !r.runs[ID(every)].every || !r.runs[ID(clock)].time || r.runs[ID(fixed)].time {
		t.Errorf("every %v, clock %v, a fixed date %v", r.runs[ID(every)].every, r.runs[ID(clock)].time, r.runs[ID(fixed)].time)
	}
	r.mu.Unlock()
	src.Set(ha.State{EntityID: "light.c", State: "on"}) // a new entity: every state changed
	until(t, r, every, "2")
}

// The source has the results as states, and a subscription to it hears
// their changes; a template no site has is dropped.
func TestSource(t *testing.T) {
	src := newStates("input_text.x", "a")
	r := newResolver(t, src)
	tp := js("return states['input_text.x'].state")
	r.SetSite("a", []site.Template{tp})
	get(t, r, tp)
	c, cancel := r.Source().Subscribe(func(id string) bool { return id == ID(tp) })
	defer cancel()
	src.Set(ha.State{EntityID: "input_text.x", State: "b"})
	select {
	case <-c.C:
		if ids := c.Take(); len(ids) != 1 || ids[0] != ID(tp) {
			t.Errorf("changes %v", ids)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no change heard")
	}
	r.SetSite("a", nil)
	if _, ok := r.Source().State(ID(tp)); ok {
		t.Error("a dropped template's result is kept")
	}
}

// Variables are values, or templates' results, which a template follows
// as it follows a state; its first result already has them.
func TestVariables(t *testing.T) {
	src := newStates("input_select.shift", "night")
	r := newResolver(t, src)
	shift := site.Template{Syntax: site.SyntaxToken, Source: "{states.input_select.shift.state}"}
	vars := site.Variables{
		"accent": {Value: "blue"},
		"deck":   {Value: map[string]any{"name": "Bridge", "number": 1.0}},
		"shift":  {Template: &shift},
	}
	a := js("return variables.shift + '-' + variables.accent + '-' + variables.deck.number")
	a.Vars = vars
	b := site.Template{Syntax: site.SyntaxToken, Source: "{variables.deck.name}: {variables.shift}", Vars: vars}
	r.SetSite("a", []site.Template{a, b})
	if got := get(t, r, a).State; got != "night-blue-1" {
		t.Errorf("a: %q", got)
	}
	if got := get(t, r, b).State; got != "Bridge: night" {
		t.Errorf("b: %q", got)
	}
	src.Set(ha.State{EntityID: "input_select.shift", State: "day"})
	until(t, r, a, "day-blue-1")
	until(t, r, b, "Bridge: day")
	// The same text with other variables is another template.
	c := a
	c.Vars = site.Variables{"accent": {Value: "red"}, "deck": vars["deck"], "shift": vars["shift"]}
	if ID(c) == ID(a) {
		t.Error("other variables, the same id")
	}
}

// Attributes come when first read, whether a template looked a state up
// or listed every state, and a whole state has them.
func TestAttributesWhenRead(t *testing.T) {
	src := newStates()
	src.Set(ha.State{EntityID: "light.a", State: "on", Attributes: map[string]any{"kind": "deck"}})
	src.Set(ha.State{EntityID: "light.b", State: "off", Attributes: map[string]any{"kind": "deck"}})
	src.Set(ha.State{EntityID: "light.c", State: "on", Attributes: map[string]any{"kind": "hull"}})
	r := newResolver(t, src)
	listed := js("return Object.keys(states).filter(k => states[k].attributes.kind === 'deck').length + '/' + JSON.stringify(states['light.c'])")
	whole := js("return JSON.stringify(states['light.a'])")
	r.SetSite("a", []site.Template{listed, whole})
	if got := get(t, r, listed).State; !strings.HasPrefix(got, "2/") || !strings.Contains(got, `"kind":"hull"`) {
		t.Errorf("listed: %q", got)
	}
	if got := get(t, r, whole).State; !strings.Contains(got, `"kind":"deck"`) || !strings.Contains(got, `"state":"on"`) {
		t.Errorf("whole: %q", got)
	}
	r.mu.Lock()
	if rd := r.runs[ID(whole)].reads["light.a"]; !rd.All {
		t.Errorf("a whole state's read: %+v, want all of it", rd)
	}
	if n := len(r.runs[ID(listed)].parts); n != 0 {
		t.Errorf("listing every state kept %d parts, want none", n)
	}
	r.mu.Unlock()
}

// renderer is a source that renders Jinja2 as the test says: each
// subscription's template and variables, and a way to report to it.
type renderer struct {
	states
	mu   sync.Mutex
	subs []*rendered
}

type rendered struct {
	template  string
	variables map[string]any
	report    func(ha.TemplateResult)
	cancelled bool
}

func (rr *renderer) RenderTemplate(template string, variables map[string]any, report func(ha.TemplateResult)) func() {
	s := &rendered{template: template, variables: variables, report: report}
	rr.mu.Lock()
	rr.subs = append(rr.subs, s)
	rr.mu.Unlock()
	return func() {
		rr.mu.Lock()
		s.cancelled = true
		rr.mu.Unlock()
	}
}

// live is the subscriptions not cancelled.
func (rr *renderer) live() []*rendered {
	rr.mu.Lock()
	defer rr.mu.Unlock()
	var out []*rendered
	for _, s := range rr.subs {
		if !s.cancelled {
			out = append(out, s)
		}
	}
	return out
}

// Home Assistant renders a Jinja2 template: its results are the
// template's, an error keeps the value, and it is sent the variables it
// names; a change of a variable that is a template subscribes it again.
func TestJinja(t *testing.T) {
	src := &renderer{states: newStates("input_select.shift", "night")}
	r := newResolver(t, src)
	shift := site.Template{Syntax: site.SyntaxToken, Source: "{states.input_select.shift.state}"}
	tp := site.Template{Syntax: site.SyntaxJinja, Source: "{{ variables.accent }}-{{ variables.shift }}",
		Vars: site.Variables{"accent": {Value: "blue"}, "shift": {Template: &shift}}}
	plain := site.Template{Syntax: site.SyntaxJinja, Source: "{{ states('sun.sun') }}", Entity: "light.bridge"}
	r.SetSite("a", []site.Template{tp, plain})
	r.Settle()
	subs := src.live()
	if len(subs) != 2 {
		t.Fatalf("%d subscriptions, want 2", len(subs))
	}
	var mine, other *rendered
	for _, s := range subs {
		if s.template == tp.Source {
			mine = s
		} else {
			other = s
		}
	}
	if v := mine.variables["variables"].(map[string]any); v["accent"] != "blue" || v["shift"] != "night" {
		t.Errorf("variables sent: %v", mine.variables)
	}
	if len(other.variables) != 0 {
		t.Errorf("a template naming no variables was sent %v", other.variables)
	}
	mine.report(ha.TemplateResult{Value: "blue-night"})
	if got := get(t, r, tp).State; got != "blue-night" {
		t.Errorf("result: %q", got)
	}
	mine.report(ha.TemplateResult{Error: "UndefinedError"})
	if st, _ := r.Source().State(ID(tp)); st.State != "blue-night" || Error(st) != "UndefinedError" {
		t.Errorf("after an error: %q, %q", st.State, Error(st))
	}
	// The variable's template changes: subscribed again with it.
	src.Set(ha.State{EntityID: "input_select.shift", State: "day"})
	r.Settle()
	subs = src.live()
	var again *rendered
	for _, s := range subs {
		if s.template == tp.Source {
			again = s
		}
	}
	if again == nil || again == mine || again.variables["variables"].(map[string]any)["shift"] != "day" {
		t.Fatalf("not subscribed again with the new variable: %+v", again)
	}
	// A dropped template's subscription ends.
	r.SetSite("a", nil)
	deadline := time.Now().Add(5 * time.Second)
	for len(src.live()) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("%d subscriptions after the site dropped them", len(src.live()))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A Jinja2 template without Home Assistant has an error; one whose first
// result is late has one until it comes.
func TestJinjaWithout(t *testing.T) {
	tp := site.Template{Syntax: site.SyntaxJinja, Source: "{{ 1 }}"}
	r := newResolver(t, newStates())
	r.SetSite("a", []site.Template{tp})
	if st := get(t, r, tp); !strings.Contains(Error(st), "need Home Assistant") {
		t.Errorf("without Home Assistant: %+v", st)
	}
	src := &renderer{states: newStates()}
	r = newResolver(t, src)
	r.FirstWait = 20 * time.Millisecond
	r.SetSite("a", []site.Template{tp})
	if st := get(t, r, tp); !strings.Contains(Error(st), "gave no result") {
		t.Errorf("late: %+v", st)
	}
	src.live()[0].report(ha.TemplateResult{Value: "1"})
	until(t, r, tp, "1")
}

// flipping is a source whose state changes while a template reads it: the
// read sees the old state.
type flipping struct {
	states
	once sync.Once
}

func (f *flipping) State(id string) (ha.State, bool) {
	st, ok := f.states.State(id)
	if id == "sensor.a" {
		f.once.Do(func() { f.Set(ha.State{EntityID: id, State: "2"}) })
	}
	return st, ok
}

// A state that changes while a template runs, before it is followed, runs
// it again.
func TestChangeWhileRunning(t *testing.T) {
	for _, tp := range []site.Template{
		{Syntax: site.SyntaxToken, Source: "{states.sensor.a.state}"},
		js("return states['sensor.a'].state"),
	} {
		src := &flipping{states: newStates("sensor.a", "1")}
		r := newResolver(t, src)
		r.SetSite("a", []site.Template{tp})
		until(t, r, tp, "2")
	}
}

// A template is pending from a change of what it read until it has run
// for it, even before the loop has seen the change, and Ran says when it
// has; a Jinja2 template never is.
func TestPendingRan(t *testing.T) {
	src := &renderer{states: newStates("sensor.power", "5")}
	r := newResolver(t, src)
	tp := js("return states['sensor.power'].state + ' W'")
	jinja := site.Template{Syntax: site.SyntaxJinja, Source: "{{ states('sensor.power') }}"}
	r.SetSite("a", []site.Template{tp, jinja})
	r.Settle()
	ids := []string{ID(tp), ID(jinja)}
	if r.Pending(ids) {
		t.Fatal("pending once settled")
	}

	r.runMu.Lock() // the loop can't run it yet
	src.Set(ha.State{EntityID: "sensor.power", State: "7"})
	ran := r.Ran()
	if !r.Pending(ids) {
		t.Error("not pending after a change of what it read")
	}
	if r.Pending([]string{ID(jinja)}) {
		t.Error("a Jinja2 template is pending")
	}
	select {
	case <-ran:
		t.Error("Ran before it ran")
	default:
	}
	r.runMu.Unlock()
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("never ran")
	}
	r.Settle()
	if got := get(t, r, tp).State; got != "7 W" {
		t.Errorf("settled with %q, want the new result", got)
	}
	if r.Pending(ids) {
		t.Error("pending after it ran")
	}
}

// Close ends the loop, the subscriptions and the engine: a later change
// runs nothing, and neither do Settle and SetSite.
func TestClose(t *testing.T) {
	src := &renderer{states: newStates("sensor.power", "5")}
	r := newResolver(t, src)
	tp := js("return states['sensor.power'].state + ' W'")
	jinja := site.Template{Syntax: site.SyntaxJinja, Source: "{{ states('sensor.power') }}"}
	r.SetSite("a", []site.Template{tp, jinja})
	r.Settle()
	if n := len(src.live()); n != 1 {
		t.Fatalf("%d Jinja2 subscriptions, want 1", n)
	}

	r.Close()
	select {
	case <-r.ended:
	default:
		t.Fatal("the loop runs on after Close")
	}
	if n := len(src.live()); n != 0 {
		t.Errorf("%d Jinja2 subscriptions after Close, want none", n)
	}
	runs := r.Runs()
	src.Set(ha.State{EntityID: "sensor.power", State: "7"})
	r.Settle()
	r.SetSite("b", []site.Template{js("return 1")})
	r.Settle()
	if got := r.Runs(); got != runs {
		t.Errorf("%d runs after Close, want none", got-runs)
	}
	if st, _ := r.Source().State(ID(tp)); st.State != "5 W" {
		t.Errorf("the result after Close is %q, want it kept", st.State)
	}
	r.Close() // again: nothing to do
}

// A resolver that never started closes too.
func TestCloseUnstarted(t *testing.T) {
	r := newResolver(t, newStates())
	r.Close()
}

// mirror is an entity written as the template of.
func mirror(of site.Template) site.Template {
	return site.Template{Syntax: site.SyntaxEntity, Of: &of, Line: of.Line}
}

// mirrorIs waits for a mirror to copy entity in state.
func mirrorIs(t *testing.T, r *Resolver, m site.Template, entity, state string) ha.State {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, _ := r.Source().State(ID(m))
		if Mirrored(st) == entity && st.State == state {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("mirror: %s %q (error %q), want %s %q", Mirrored(st), st.State, Error(st), entity, state)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A templated entity's mirror copies the entity its template names: its
// state and attributes, following the entity's changes and the template's
// new result, and is unavailable while Home Assistant hasn't the entity.
func TestMirror(t *testing.T) {
	src := newStates("input_select.room", "bridge", "light.galley", "off")
	src.Set(ha.State{EntityID: "light.bridge", State: "on", Attributes: map[string]any{"brightness": 200, "friendly_name": "Bridge"}})
	r := newResolver(t, src)
	m := mirror(js("return 'light.' + states['input_select.room'].state"))
	if !site.IsMirror(ID(m)) || ID(m) == ID(*m.Of) {
		t.Fatalf("mirror id %s", ID(m))
	}
	r.SetSite("a", []site.Template{m})
	st := get(t, r, m)
	if Mirrored(st) != "light.bridge" || st.State != "on" || st.Attributes["brightness"] != 200 || st.Attributes["friendly_name"] != "Bridge" {
		t.Fatalf("mirror %+v", st)
	}
	src.Set(ha.State{EntityID: "light.bridge", State: "off"})
	mirrorIs(t, r, m, "light.bridge", "off")
	src.Set(ha.State{EntityID: "input_select.room", State: "galley"})
	mirrorIs(t, r, m, "light.galley", "off")
	src.Set(ha.State{EntityID: "input_select.room", State: "sickbay"})
	mirrorIs(t, r, m, "light.sickbay", "unavailable")
	src.Set(ha.State{EntityID: "light.sickbay", State: "on"})
	mirrorIs(t, r, m, "light.sickbay", "on")

	// A result that isn't an entity id keeps the entity it had.
	src.Set(ha.State{EntityID: "input_select.room", State: "Main Bridge"})
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, _ := r.Source().State(ID(m))
		if Error(st) != "" {
			if Mirrored(st) != "light.sickbay" || st.State != "on" {
				t.Errorf("with a bad result: %+v", st)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a result that isn't an entity id gave no error")
		}
		time.Sleep(5 * time.Millisecond)
	}
	src.Set(ha.State{EntityID: "light.sickbay", State: "off"})
	deadline = time.Now().Add(5 * time.Second)
	for {
		st, _ := r.Source().State(ID(m))
		if st.State == "off" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the kept entity isn't followed")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A template whose entity is a mirror reads the entity it names: its
// state, and as entity_id, its id.
func TestMirrorAsEntity(t *testing.T) {
	src := newStates("input_select.room", "bridge", "light.bridge", "on", "light.galley", "off")
	r := newResolver(t, src)
	m := mirror(js("return 'light.' + states['input_select.room'].state"))
	name := site.Template{Syntax: site.SyntaxJS, Source: "return entity.entity_id + ' ' + entity.state", Entity: ID(m), Line: 2}
	tok := site.Template{Syntax: site.SyntaxToken, Source: "is {entity.state}", Entity: ID(m), Line: 3}
	r.SetSite("a", []site.Template{m, name, tok})
	until(t, r, name, "light.bridge on")
	until(t, r, tok, "is on")
	src.Set(ha.State{EntityID: "input_select.room", State: "galley"})
	until(t, r, name, "light.galley off")
	until(t, r, tok, "is off")
}

// A Jinja2 template whose entity is a mirror is sent, as entity, the
// entity the mirror names, and again when it names another; a mirror of a
// Jinja2 template follows its result.
func TestJinjaMirror(t *testing.T) {
	src := &renderer{states: newStates("input_select.room", "bridge", "light.bridge", "on", "light.galley", "off")}
	r := newResolver(t, src)
	m := mirror(js("return 'light.' + states['input_select.room'].state"))
	tp := site.Template{Syntax: site.SyntaxJinja, Source: "{{ states(entity) }}", Entity: ID(m)}
	jm := mirror(site.Template{Syntax: site.SyntaxJinja, Source: "{{ 'light.galley' }}"})
	r.SetSite("a", []site.Template{m, tp, jm})
	r.Settle()
	sent := func() any {
		for _, s := range src.live() {
			if s.template == tp.Source {
				return s.variables["entity"]
			}
		}
		return nil
	}
	if got := sent(); got != "light.bridge" {
		t.Errorf("entity sent %v, want light.bridge", got)
	}
	src.Set(ha.State{EntityID: "input_select.room", State: "galley"})
	r.Settle()
	if got := sent(); got != "light.galley" {
		t.Errorf("entity sent %v after the mirror changed, want light.galley", got)
	}
	for _, s := range src.live() {
		if s.template == "{{ 'light.galley' }}" {
			s.report(ha.TemplateResult{Value: "light.galley"})
		}
	}
	mirrorIs(t, r, jm, "light.galley", "off")
}

// A change of a mirror's entity is copied into it at once, with no run of
// its template or of itself; a template that reads the mirror runs again.
func TestMirrorRefresh(t *testing.T) {
	src := newStates("input_select.room", "bridge", "light.bridge", "off")
	r := newResolver(t, src)
	m := mirror(js("return 'light.' + states['input_select.room'].state"))
	tok := site.Template{Syntax: site.SyntaxToken, Source: "is {entity.state}", Entity: ID(m), Line: 3}
	r.SetSite("a", []site.Template{m, tok})
	until(t, r, tok, "is off")
	settle(r)
	n := r.made.Load()
	src.Set(ha.State{EntityID: "light.bridge", State: "on", Attributes: map[string]any{"brightness": 10}})
	r.Settle()
	st, _ := r.Source().State(ID(m))
	if st.State != "on" || st.Attributes["brightness"] != 10 {
		t.Fatalf("mirror %+v after its entity changed", st)
	}
	until(t, r, tok, "is on")
	settle(r)
	if got := r.made.Load() - n; got != 1 {
		t.Errorf("%d runs after the entity changed, want 1 (the token template's)", got)
	}
}

// A change that comes while a pass runs is taken before the pass's next
// template: a mirror copies its entity's change once the template running
// has run, not after every template due.
func TestMirrorMidPass(t *testing.T) {
	src := newStates("input_text.go", "a", "input_select.room", "bridge", "light.bridge", "off")
	r := newResolver(t, src)
	slow := func(n int) site.Template {
		return js(fmt.Sprintf("var t = Date.now(); while (Date.now() - t < 300) {} return states['input_text.go'].state + %d", n))
	}
	s1, s2 := slow(1), slow(2)
	m := mirror(js("return 'light.' + states['input_select.room'].state"))
	r.SetSite("a", []site.Template{s1, s2, m})
	until(t, r, s1, "a1")
	until(t, r, s2, "a2")
	mirrorIs(t, r, m, "light.bridge", "off")

	src.Set(ha.State{EntityID: "input_text.go", State: "b"}) // a pass of both, 600 ms
	time.Sleep(100 * time.Millisecond)
	src.Set(ha.State{EntityID: "light.bridge", State: "on"})
	mirrorIs(t, r, m, "light.bridge", "on")
	st1, _ := r.Source().State(ID(s1))
	st2, _ := r.Source().State(ID(s2))
	if st1.State == "b1" && st2.State == "b2" {
		t.Error("the mirror copied its entity's change only after the whole pass")
	}
	until(t, r, s1, "b1")
	until(t, r, s2, "b2")
}
