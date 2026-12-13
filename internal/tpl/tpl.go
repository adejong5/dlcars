// Package tpl works out the site file's templates ([[[ JavaScript ]]] and
// LCARdS's {tokens}) from Home Assistant's states, and keeps each one's
// result as a state of its own, tpl.<hash>, set only when it changes: the
// pages follow a template as they follow an entity.
//
// A template is run again when what it read of a state changes: the state,
// an attribute it read, or all of it when it read all of it; when an entity
// it asked for that Home Assistant didn't have comes; at most once a
// minute, on any change, when it listed every state; and each minute when
// it read the clock, as Home Assistant does with its own templates.
package tpl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/jsvm"
	"github.com/adejong5/dlcars/internal/site"
	"modernc.org/quickjs"
)

// Domain is the results' domain: a template's result is the state
// tpl.<hash> (ID).
const Domain = "tpl"

const (
	// timeLimit and memory are each JavaScript run's limits.
	timeLimit = time.Second
	memory    = 16 << 20
	// restFor is how long a template that ran past its time limit isn't
	// run again, whatever its states do: its result stays as it was.
	restFor = time.Minute
	// everyGap is the least time between two runs of a template that
	// listed every state, which any change runs again.
	everyGap = time.Minute
	// maxAttributes is how many attributes of a state a template may read
	// by name before all of it is followed.
	maxAttributes = 32
)

// ID is the entity id of a template's result.
func ID(t site.Template) string {
	h := sha256.Sum256([]byte(t.Key()))
	return Domain + "." + hex.EncodeToString(h[:8])
}

// IsID reports whether id is a template's result.
func IsID(id string) bool { return strings.HasPrefix(id, Domain+".") }

// Error is a template's result's last error, or "": a template that fails
// keeps the value it gave last, and says why in its state's error
// attribute.
func Error(st ha.State) string {
	e, _ := st.Attributes["error"].(string)
	return e
}

// Resolver runs templates and keeps their results (Source).
type Resolver struct {
	src   ha.Source // Home Assistant's states, which templates read
	store *ha.Store // their results
	log   *slog.Logger

	poolOnce sync.Once
	pool     *jsvm.Pool

	mu    sync.Mutex
	runs  map[string]*run     // by ID
	sites map[string][]string // the templates each site has, by ID
	due   map[string]time.Time
	// follow is which templates each entity's changes may run again, and
	// "" those that listed every state; read without a lock by the
	// subscription's filter.
	follow  atomic.Pointer[map[string][]string]
	wake    chan struct{}
	started bool
	changes *ha.Changes // the loop's subscription, once started
	// runMu is held while changes are taken and templates run: by the
	// loop, and by Settle.
	runMu sync.Mutex

	// Rest and Every are restFor and everyGap; the tests shorten them.
	Rest, Every time.Duration
	made        atomic.Int64 // runs made (the tests count them)
}

// run is a template and what its last run read.
type run struct {
	t       site.Template
	first   chan struct{} // closed after its first run
	ran     bool
	parts   map[string]string // each state it read: what it read of it then (part)
	reads   map[string]read
	every   bool
	time    bool
	lastRun time.Time
	resting time.Time // until when it isn't run again: it ran past its time limit
}

// read is what a run read of a state: its state, attributes by name, or
// all of it.
type read struct {
	State      bool     `json:"state"`
	Attributes []string `json:"attributes"`
	All        bool     `json:"all"`
}

// New returns a resolver of templates on src's states.
func New(src ha.Source, log *slog.Logger) *Resolver {
	r := &Resolver{src: src, store: ha.NewStore(), log: log, runs: map[string]*run{}, sites: map[string][]string{},
		due: map[string]time.Time{}, wake: make(chan struct{}, 1), Rest: restFor, Every: everyGap}
	r.follow.Store(&map[string][]string{})
	return r
}

// SetSite makes a site's templates ts, in place of those it had: new ones
// are run, and those no site has any more are dropped. nil drops them all.
func (r *Resolver) SetSite(siteName string, ts []site.Template) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for _, t := range withVars(ts) {
		id := ID(t)
		if slices.Contains(ids, id) {
			continue
		}
		ids = append(ids, id)
		if r.runs[id] == nil {
			r.runs[id] = &run{t: t, first: make(chan struct{})}
			r.due[id] = time.Time{}
		}
	}
	if len(ids) == 0 {
		delete(r.sites, siteName)
	} else {
		r.sites[siteName] = ids
	}
	for id, rn := range r.runs {
		if !r.used(id) {
			if !rn.ran { // its waiters find it gone
				rn.ran = true
				close(rn.first)
			}
			delete(r.runs, id)
			delete(r.due, id)
			r.store.Delete(id)
		}
	}
	r.refollow()
	if len(r.due) > 0 && !r.started {
		r.started = true
		r.changes, _ = r.src.Subscribe(func(id string) bool {
			f := *r.follow.Load()
			return len(f[id]) > 0 || len(f[""]) > 0
		})
		r.store.Join(r.changes) // variables' results, which templates read
		go r.loop()
	}
	r.poke()
}

// withVars is ts with the templates of the variables they read, which run
// as templates of their own.
func withVars(ts []site.Template) []site.Template {
	out := slices.Clone(ts)
	for _, t := range ts {
		for _, v := range t.Vars {
			if v.Template != nil {
				out = append(out, *v.Template)
			}
		}
	}
	return out
}

// readsVarTemplates reports whether t reads a variable that is a template.
func readsVarTemplates(t site.Template) bool {
	for _, v := range t.Vars {
		if v.Template != nil {
			return true
		}
	}
	return false
}

// used reports whether a site has the template id. r.mu is held.
func (r *Resolver) used(id string) bool {
	for _, ids := range r.sites {
		if slices.Contains(ids, id) {
			return true
		}
	}
	return false
}

// Runs counts the runs made so far.
func (r *Resolver) Runs() int64 { return r.made.Load() }

// Get is a template's result, once it has run: it waits for the first
// run, or for ctx. ok is false for a template no site has.
func (r *Resolver) Get(ctx context.Context, id string) (ha.State, bool) {
	r.mu.Lock()
	rn := r.runs[id]
	r.mu.Unlock()
	if rn == nil {
		return ha.State{}, false
	}
	select {
	case <-rn.first:
	case <-ctx.Done():
		return ha.State{}, false
	}
	return r.store.Get(id)
}

func (r *Resolver) poke() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// refollow rebuilds which templates each entity's changes concern. r.mu
// is held.
func (r *Resolver) refollow() {
	f := map[string][]string{}
	for id, rn := range r.runs {
		for e := range rn.parts {
			f[e] = append(f[e], id)
		}
		if rn.every {
			f[""] = append(f[""], id)
		}
	}
	r.follow.Store(&f)
}

// loop runs the templates that are due, and marks those a change concerns
// due.
func (r *Resolver) loop() {
	timer := time.NewTimer(time.Hour)
	for {
		select {
		case <-r.changes.C:
		case <-r.wake:
		case <-timer.C:
		}
		r.runMu.Lock()
		r.changed(r.changes.Take())
		next := r.runDue()
		r.runMu.Unlock()
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(time.Until(next))
	}
}

// Settle runs, before it returns, what the changes so far make due: the
// results are then those of the states as they are, but for templates
// resting or waiting for their minute. For the tests.
func (r *Resolver) Settle() {
	r.mu.Lock()
	started := r.started
	r.mu.Unlock()
	if !started {
		return
	}
	r.runMu.Lock()
	defer r.runMu.Unlock()
	// A variable's new result makes the templates that read it due: until
	// a pass changes nothing.
	for {
		ids := r.changes.Take()
		r.changed(ids)
		r.runDue()
		if len(ids) == 0 {
			return
		}
	}
}

// changed marks the templates that read what changed of ids due.
func (r *Resolver) changed(ids []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f := *r.follow.Load()
	now := time.Now()
	for _, e := range ids {
		for _, id := range f[e] {
			rn := r.runs[id]
			if rn == nil || rn.every {
				continue
			}
			if rn.parts[e] != r.part(e, rn.reads[e]) {
				r.dueAt(id, now)
			}
		}
	}
	for _, id := range f[""] {
		if rn := r.runs[id]; rn != nil {
			r.dueAt(id, rn.lastRun.Add(r.Every))
		}
	}
}

// dueAt makes a template due at t, unless it already is sooner. r.mu is
// held.
func (r *Resolver) dueAt(id string, t time.Time) {
	if d, ok := r.due[id]; !ok || t.Before(d) {
		r.due[id] = t
	}
}

// part is what a template read of a state, as it is now; "-" when Home
// Assistant doesn't have it.
func (r *Resolver) part(e string, rd read) string {
	st, ok := r.Source().State(e)
	if !ok {
		return "-"
	}
	var v any
	switch {
	case rd.All:
		v = []any{st.State, st.Attributes}
	default:
		a := map[string]any{}
		for _, k := range rd.Attributes {
			a[k] = st.Attributes[k]
		}
		s := ""
		if rd.State {
			s = st.State
		}
		v = []any{s, a}
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// runDue runs the templates due now, and returns when the next one is
// due.
func (r *Resolver) runDue() time.Time {
	for {
		now := time.Now()
		r.mu.Lock()
		// A template due now, those that read no variables' templates
		// first: a template's variables have their results before it runs.
		var id string
		rank := 2
		next := now.Add(time.Hour)
		for k, t := range r.due {
			if t.After(now) {
				if t.Before(next) {
					next = t
				}
				continue
			}
			rk := 0
			if rn := r.runs[k]; rn != nil && readsVarTemplates(rn.t) {
				rk = 1
			}
			if rk < rank {
				id, rank = k, rk
			}
		}
		if id == "" {
			r.mu.Unlock()
			return next
		}
		delete(r.due, id)
		rn := r.runs[id]
		r.mu.Unlock()
		if rn == nil {
			continue
		}
		r.runOne(id, rn)
	}
}

// result is a run's outcome: the script's, or a token template's.
type result struct {
	Value   *string         `json:"value"`
	Error   string          `json:"error"`
	Reads   map[string]read `json:"reads"`
	Missing []string        `json:"missing"`
	Every   bool            `json:"every"`
	Time    bool            `json:"time"`
}

// runOne runs a template, sets its result, and keeps what it read.
func (r *Resolver) runOne(id string, rn *run) {
	now := time.Now()
	if now.Before(rn.resting) {
		r.mu.Lock()
		r.dueAt(id, rn.resting)
		r.mu.Unlock()
		return
	}
	r.made.Add(1)
	var res result
	var err error
	switch rn.t.Syntax {
	case site.SyntaxJS:
		res, err = r.runJS(rn.t)
	case site.SyntaxToken:
		res = r.runTokens(rn.t)
	default:
		err = fmt.Errorf("templates in %s aren't run", rn.t.Syntax)
	}
	if err != nil {
		res.Error = err.Error()
	}
	timedOut := errors.Is(err, jsvm.ErrTimeout)

	old, _ := r.store.Get(id)
	st := ha.State{EntityID: id, State: old.State, LastUpdated: now}
	if res.Error == "" && res.Value != nil {
		st.State = *res.Value
	} else {
		if timedOut {
			res.Error = fmt.Sprintf("it ran past its time limit (%s), and isn't run again for %s", timeLimit, r.Rest)
		}
		st.Attributes = map[string]any{"error": res.Error}
		if old.Attributes["error"] != res.Error {
			r.log.Warn("template failed; its value stays as it was", "line", rn.t.Line, "error", res.Error)
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.runs[id] != rn {
		return // dropped while it ran
	}
	r.store.Set(st)
	rn.lastRun = now
	if timedOut {
		rn.resting = now.Add(r.Rest)
		r.dueAt(id, rn.resting)
	}
	if !timedOut {
		// What it read; a run that timed out keeps the last. One that
		// listed every state runs again on any change (changed), so what
		// it read of each isn't kept.
		rn.reads, rn.parts = map[string]read{}, map[string]string{}
		if res.Every {
			res.Reads, res.Missing = nil, nil
		}
		for e, rd := range res.Reads {
			if len(rd.Attributes) > maxAttributes {
				rd = read{All: true}
			}
			rn.reads[e] = rd
			rn.parts[e] = r.part(e, rd)
		}
		for _, e := range res.Missing {
			rn.reads[e] = read{}
			rn.parts[e] = r.part(e, read{})
		}
		rn.every, rn.time = res.Every, res.Time
	}
	if rn.time {
		r.dueAt(id, now.Truncate(time.Minute).Add(time.Minute))
	}
	if !rn.ran {
		rn.ran = true
		close(rn.first)
	}
	r.refollow()
}

// runTokens works out a token template: each token's state or attribute,
// as its raw value (LCARdS formats them for display in a browser).
func (r *Resolver) runTokens(t site.Template) result {
	res := result{Reads: map[string]read{}}
	var b strings.Builder
	at := 0
	for _, tk := range site.Tokens(t.Source) {
		b.WriteString(t.Source[at:tk.Start])
		at = tk.End
		if tk.Path[0] == "variables" {
			b.WriteString(r.varText(t.Vars[tk.Path[1]], tk.Path[2:], res.Reads))
			continue
		}
		e := tk.Entity(t.Entity)
		field, attr := tk.Field()
		st, ok := r.src.State(e)
		rd := res.Reads[e]
		if !ok {
			res.Missing = append(res.Missing, e)
			continue
		}
		switch field {
		case "state":
			rd.State = true
			b.WriteString(st.State)
		case "name":
			rd.Attributes = append(rd.Attributes, "friendly_name")
			name, _ := st.Attributes["friendly_name"].(string)
			if name == "" {
				name = e
			}
			b.WriteString(name)
		case "attributes":
			rd.Attributes = append(rd.Attributes, attr)
			if v, ok := st.Attributes[attr]; ok && v != nil {
				b.WriteString(fmt.Sprint(v))
			}
		}
		slices.Sort(rd.Attributes)
		rd.Attributes = slices.Compact(rd.Attributes)
		res.Reads[e] = rd
	}
	b.WriteString(t.Source[at:])
	v := b.String()
	res.Value = &v
	return res
}

// varText is a variable as a token gives it, or the part of it path
// names: a template's result, which it reads (reads), or the value.
func (r *Resolver) varText(v site.Var, path []string, reads map[string]read) string {
	if v.Template != nil {
		id := ID(*v.Template)
		reads[id] = read{State: true}
		st, _ := r.store.Get(id)
		return st.State
	}
	x := v.Value
	for _, k := range path {
		m, ok := x.(map[string]any)
		if !ok {
			return ""
		}
		x = m[k]
	}
	switch x := x.(type) {
	case nil:
		return ""
	case string:
		return x
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		return string(b)
	}
	return fmt.Sprint(x)
}

// varsJSON is a template's variables as its run takes them: each one's
// value, or its template's result's id.
func varsJSON(vs site.Variables) string {
	m := map[string]any{}
	for k, v := range vs {
		if v.Template != nil {
			m[k] = map[string]any{"id": ID(*v.Template)}
		} else {
			m[k] = map[string]any{"value": v.Value}
		}
	}
	b, _ := json.Marshal(m)
	return string(b)
}

// runJS runs a JavaScript template.
func (r *Resolver) runJS(t site.Template) (result, error) {
	r.poolOnce.Do(func() {
		r.pool = jsvm.New("template", script, 1, timeLimit, memory)
		r.pool.Setup(func(vm *quickjs.VM) error {
			if err := vm.RegisterHostFunc("dlcarsState", func(args []any) (any, error) {
				id, _ := args[0].(string)
				if IsID(id) {
					return "", nil
				}
				st, ok := r.src.State(id)
				if !ok {
					return "", nil
				}
				// its attributes come when read (dlcarsAttrs)
				b, err := json.Marshal(map[string]any{"entity_id": st.EntityID, "state": st.State, "last_updated": st.LastUpdated})
				return string(b), err
			}); err != nil {
				return err
			}
			if err := vm.RegisterHostFunc("dlcarsAttrs", func(args []any) (any, error) {
				id, _ := args[0].(string)
				st, ok := r.src.State(id)
				if !ok || IsID(id) {
					return "", nil
				}
				b, err := json.Marshal(st.Attributes)
				return string(b), err
			}); err != nil {
				return err
			}
			if err := vm.RegisterHostFunc("dlcarsVar", func(args []any) (any, error) {
				id, _ := args[0].(string)
				if !IsID(id) {
					return nil, nil
				}
				st, ok := r.store.Get(id)
				if !ok {
					return nil, nil
				}
				return st.State, nil
			}); err != nil {
				return err
			}
			// every state, as [id, state, last updated], for a template
			// that lists them
			return vm.RegisterHostFunc("dlcarsStates", func([]any) (any, error) {
				all := r.src.All()
				out := make([][3]any, len(all))
				for i, st := range all {
					out[i] = [3]any{st.EntityID, st.State, st.LastUpdated}
				}
				b, err := json.Marshal(out)
				return string(b), err
			})
		})
	})
	var res result
	err := r.pool.Do(func(vm *quickjs.VM) error {
		v, err := vm.Call("dlcarsRun", t.Source, t.Entity, varsJSON(t.Vars))
		if err != nil {
			return err
		}
		s, _ := v.(string)
		return json.Unmarshal([]byte(s), &res)
	})
	if err != nil {
		return result{}, err
	}
	if res.Error == "" && res.Value == nil {
		empty := ""
		res.Value = &empty
	}
	return res, nil
}

// Source is src with the templates' results: tpl.<hash> is a state like
// any other, and a subscription follows its changes too.
func (r *Resolver) Source() ha.Source { return source{r.src, r} }

type source struct {
	ha.Source
	r *Resolver
}

func (s source) State(id string) (ha.State, bool) {
	if IsID(id) {
		return s.r.store.Get(id)
	}
	return s.Source.State(id)
}

func (s source) Subscribe(want func(id string) bool) (*ha.Changes, func()) {
	c, cancel := s.Source.Subscribe(want)
	undo := s.r.store.Join(c)
	return c, func() { cancel(); undo() }
}

func (s source) Version() uint64 { return s.Source.Version() + s.r.store.Version() }
