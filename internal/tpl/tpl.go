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
const Domain = site.TemplateDomain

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
	// firstWait is how long a Jinja2 template's first result may take, as
	// LCARdS waits for it: past it, the template has an error until its
	// result comes.
	firstWait = 5 * time.Second
)

// ID is the entity id of a template's result.
func ID(t site.Template) string { return t.ID() }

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
	// done is closed by Close, which ends the loop; ended is closed when
	// it has; unfollow ends the loop's subscription.
	done     chan struct{}
	ended    chan struct{}
	closed   bool
	unfollow []func()
	// runMu is held while changes are taken and templates run: by the
	// loop, and by Settle.
	runMu sync.Mutex
	// seen is the states the running template has looked up, as it first
	// saw them (the zero state for one that wasn't there): its later
	// lookups see the same, and what it read of each is noted from them, so
	// a change while it runs runs it again. Held with runMu.
	seen map[string]ha.State

	// Rest, Every and FirstWait are restFor, everyGap and firstWait; the
	// tests shorten them.
	Rest, Every, FirstWait time.Duration
	made                   atomic.Int64 // runs made (the tests count them)

	// running is the template running now; ran is closed after each run
	// (Ran); wanted are the templates a stream waits for (Pending), which
	// run first; parts are what has been read of states for Pending, at
	// partsAt, the source's version. Held with mu.
	running string
	ran     chan struct{}
	wanted  map[string]bool
	parts   map[partKey]string
	partsAt uint64

	// OnError, if set before the first SetSite, hears of each template
	// whose error comes, changes or goes, by its ID, on a goroutine of its
	// own.
	OnError func(id string)
}

// run is a template and what its last run read.
// partKey is a read of a state, for Resolver.parts.
type partKey struct {
	entity string
	read   string
}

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
	// A Jinja2 template's subscription (Home Assistant renders it), and
	// the variables it was sent with.
	cancel func()
	sent   string
	// target is the entity a mirror (SyntaxEntity) copies: followed, but
	// not among parts, since its change is copied at once (refresh).
	target string
}

// read is what a run read of a state: its state, attributes by name, or
// all of it.
type read struct {
	State      bool     `json:"state"`
	Attributes []string `json:"attributes"`
	All        bool     `json:"all"`
}

// key is the read as a map key.
func (rd read) key() string {
	return fmt.Sprintf("%t|%t|%s", rd.State, rd.All, strings.Join(rd.Attributes, "\x00"))
}

// New returns a resolver of templates on src's states.
func New(src ha.Source, log *slog.Logger) *Resolver {
	r := &Resolver{src: src, store: ha.NewStore(), log: log, runs: map[string]*run{}, sites: map[string][]string{},
		due: map[string]time.Time{}, wake: make(chan struct{}, 1), done: make(chan struct{}), ended: make(chan struct{}), Rest: restFor, Every: everyGap, FirstWait: firstWait}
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
			if rn.cancel != nil {
				go rn.cancel()
			}
			delete(r.runs, id)
			delete(r.due, id)
			delete(r.wanted, id)
			r.store.Delete(id)
		}
	}
	r.refollow()
	r.ranOne() // dropped templates are pending no more
	if len(r.due) > 0 && !r.started && !r.closed {
		r.started = true
		var cancel func()
		r.changes, cancel = r.src.Subscribe(func(id string) bool {
			f := *r.follow.Load()
			return len(f[id]) > 0 || len(f[""]) > 0
		})
		// variables' results, which templates read
		r.unfollow = []func(){cancel, r.store.Join(r.changes)}
		go r.loop()
	}
	r.poke()
}

// withVars is ts with the templates of the variables they read, and
// entities' templates, which run as templates of their own.
func withVars(ts []site.Template) []site.Template {
	out := slices.Clone(ts)
	for i := 0; i < len(out); i++ { // out grows as it goes
		t := out[i]
		if t.Of != nil {
			out = append(out, *t.Of)
		}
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

// Close stops the resolver, and returns when it has: its loop ends once
// the template running has run, its subscriptions end (Home Assistant's
// for Jinja2 templates too), and its engine closes. The results stay as
// they are; SetSite and Settle afterwards run nothing.
func (r *Resolver) Close() {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	r.closed = true
	started := r.started
	close(r.done)
	for _, cancel := range r.unfollow {
		cancel()
	}
	r.mu.Unlock()
	// With runMu, no template is running, and the loop runs no other.
	r.runMu.Lock()
	var cancels []func()
	r.mu.Lock()
	for _, rn := range r.runs {
		if rn.cancel != nil {
			cancels = append(cancels, rn.cancel)
			rn.cancel = nil
		}
	}
	r.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	r.poolOnce.Do(func() {}) // none is made after this
	if r.pool != nil {
		r.pool.Close()
	}
	r.runMu.Unlock()
	if started {
		<-r.ended
	}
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
		if rn.target != "" {
			f[rn.target] = append(f[rn.target], id)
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
	defer close(r.ended)
	timer := time.NewTimer(time.Hour)
	for {
		select {
		case <-r.done:
			timer.Stop()
			return
		case <-r.changes.C:
		case <-r.wake:
		case <-timer.C:
		}
		r.runMu.Lock()
		select {
		case <-r.done: // closed while it waited
			r.runMu.Unlock()
			timer.Stop()
			return
		default:
		}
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
	started := r.started && !r.closed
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

// changed marks the templates that read what changed of ids due, and
// copies a changed entity into the mirrors of it at once: a mirror needn't
// wait for a run.
func (r *Resolver) changed(ids []string) {
	if len(ids) == 0 {
		return
	}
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
			if rn.target == e {
				r.refresh(id, rn)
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
	return partOf(st, ok, rd)
}

// partOf is what a read of st reads of it; "-" for a state that isn't
// there (ok false).
func partOf(st ha.State, ok bool, rd read) string {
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
// due. Before each it takes the changes that came while the last ran: a
// mirror copies its entity's then, and the templates they concern are due
// in this pass, not the next.
func (r *Resolver) runDue() time.Time {
	for {
		r.changed(r.changes.Take())
		now := time.Now()
		r.mu.Lock()
		// A template due now: those that read no variables' templates
		// first, then those that do, then entities' mirrors, then templates
		// whose entity is a mirror: what a template reads has its result
		// before it runs.
		var id string
		rank := 8
		next := now.Add(time.Hour)
		for k, t := range r.due {
			if t.After(now) {
				if t.Before(next) {
					next = t
				}
				continue
			}
			rk := 0
			switch rn := r.runs[k]; {
			case rn == nil:
			case site.IsMirror(rn.t.Entity):
				rk = 6
			case rn.t.Syntax == site.SyntaxEntity:
				rk = 4
			case readsVarTemplates(rn.t):
				rk = 2
			}
			if !r.wanted[k] {
				rk++ // a stream waits for the others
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
		delete(r.wanted, id)
		rn := r.runs[id]
		if rn != nil {
			r.running = id
		}
		r.mu.Unlock()
		if rn == nil {
			continue
		}
		r.runOne(id, rn)
		r.mu.Lock()
		r.running = ""
		r.ranOne()
		r.mu.Unlock()
	}
}

// Pending reports whether any of the templates ids will run for a change
// it hasn't run for yet: a change of a state it read, which the loop may
// not have seen yet, or one that made it due now, or it is running. A
// stream holds back what is drawn with it until it is pending no more
// (Ran), so that a state's change and the result it makes are sent
// together; the templates it waits for run before the others.
//
// A Jinja2 template is never pending: Home Assistant sends a result only
// when it changes. Nor is one that lists every state, which runs at most
// once a minute, or one resting after it ran past its time limit.
func (r *Resolver) Pending(ids []string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.anyPending(ids, time.Now())
}

// Ran is closed after the next template runs, or is dropped: a stream
// asks Pending again then. Ask for it before Pending, so as not to miss
// the run that ends it.
func (r *Resolver) Ran() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ran == nil {
		r.ran = make(chan struct{})
	}
	return r.ran
}

// ranOne closes Ran's channel. Held with mu.
func (r *Resolver) ranOne() {
	if r.ran != nil {
		close(r.ran)
		r.ran = nil
	}
}

// anyPending is Pending, with mu held. What it read of a state is worked
// out once for a version of the states, however many streams ask.
func (r *Resolver) anyPending(ids []string, now time.Time) bool {
	if v := r.Source().Version(); v != r.partsAt || r.parts == nil {
		r.parts, r.partsAt = map[partKey]string{}, v
	}
	for _, id := range ids {
		rn := r.runs[id]
		if rn == nil || rn.t.Syntax == site.SyntaxJinja || rn.every || now.Before(rn.resting) {
			continue
		}
		pending := r.running == id
		if t, ok := r.due[id]; ok && !t.After(now) {
			pending = true
		}
		for e, p := range rn.parts {
			if pending {
				break
			}
			rd := rn.reads[e]
			k := partKey{e, rd.key()}
			cur, ok := r.parts[k]
			if !ok {
				cur = r.part(e, rd)
				r.parts[k] = cur
			}
			pending = p != cur
		}
		if pending {
			if r.wanted == nil {
				r.wanted = map[string]bool{}
			}
			r.wanted[id] = true
			return true
		}
	}
	return false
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
	r.seen = map[string]ha.State{}
	switch rn.t.Syntax {
	case site.SyntaxJinja:
		r.runJinja(id, rn)
		return
	case site.SyntaxEntity:
		r.runMirror(id, rn)
		return
	}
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
	r.setResult(st, old)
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
			rn.parts[e] = r.seenPart(e, rd)
		}
		for _, e := range res.Missing {
			rn.reads[e] = read{}
			rn.parts[e] = "-" // as it was when looked up
		}
		rn.every, rn.time = res.Every, res.Time
		r.stale(id, rn, now)
	}
	if rn.time {
		r.dueAt(id, now.Truncate(time.Minute).Add(time.Minute))
	}
	// What it follows is published before its first result is waited
	// for no more: a change from then on runs it again.
	r.refollow()
	if !rn.ran {
		rn.ran = true
		close(rn.first)
	}
}

// runMirror sets an entity's mirror: a copy of the entity its template's
// result names, with its id as the MirrorAttr attribute; unavailable when
// Home Assistant doesn't have it. A result that isn't an entity id keeps
// the entity the mirror had, and says why in its error attribute. It runs
// again when the result changes, and when the entity does; its first
// result waits for its template's.
func (r *Resolver) runMirror(id string, rn *run) {
	reads := map[string]read{}
	of := ID(*rn.t.Of)
	reads[of] = read{State: true}
	res, has := r.look(of)
	old, _ := r.store.Get(id)
	target, why := strings.TrimSpace(res.State), ""
	switch {
	case !has: // no result yet: it runs again with the first
		target = Mirrored(old)
	case res.State == "" && Error(res) != "": // its template says why
		target = Mirrored(old)
	case !site.IsEntityID(target):
		why = fmt.Sprintf("its template gave %q, which isn't an entity id like light.bridge", res.State)
		target = Mirrored(old)
	}
	if why != "" && Error(old) != why {
		r.log.Warn("templated entity: it stays the entity it was", "line", rn.t.Line, "error", why)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.runs[id] != rn {
		return
	}
	rn.target = target
	r.setResult(r.mirrorState(id, target, why), old)
	rn.lastRun = time.Now()
	r.keepReads(id, rn, reads)
	if !rn.ran && has {
		rn.ran = true
		close(rn.first)
	}
}

// refresh copies a mirror's entity into it again, after a change of the
// entity: the mirror keeps its error, if any. r.mu is held.
func (r *Resolver) refresh(id string, rn *run) {
	old, _ := r.store.Get(id)
	r.setResult(r.mirrorState(id, rn.target, Error(old)), old)
}

// mirrorState is a mirror of target, with why as its error ("" none).
func (r *Resolver) mirrorState(id, target, why string) ha.State {
	st := ha.State{EntityID: id, State: "unavailable", Attributes: map[string]any{}}
	if target != "" {
		if ts, ok := r.Source().State(target); ok {
			st.State, st.LastUpdated = ts.State, ts.LastUpdated
			for k, v := range ts.Attributes {
				st.Attributes[k] = v
			}
		}
	}
	st.Attributes[MirrorAttr] = target
	if why != "" {
		st.Attributes["error"] = why
	}
	return st
}

// MirrorAttr is the attribute of a templated entity's mirror that is the
// entity it names: not entity_id, which a group's attributes have.
const MirrorAttr = "dlcars_entity"

// Mirrored is the entity a templated entity's mirror names, or "".
func Mirrored(st ha.State) string {
	e, _ := st.Attributes[MirrorAttr].(string)
	return e
}

// stale makes a template that ran due again if what it read has changed
// since: a change while it ran, before it was followed, passed it by. r.mu
// is held.
func (r *Resolver) stale(id string, rn *run, now time.Time) {
	for e, rd := range rn.reads {
		if rn.parts[e] != r.part(e, rd) {
			r.dueAt(id, now)
			r.poke()
			return
		}
	}
}

// look is a state for the running template, as it first saw it (seen).
func (r *Resolver) look(id string) (ha.State, bool) {
	if st, ok := r.seen[id]; ok {
		return st, st.EntityID != ""
	}
	st, ok := r.Source().State(id)
	if !ok {
		st = ha.State{}
	}
	r.seen[id] = st
	return st, ok
}

// seenPart is what the running template read of e, from what it saw.
func (r *Resolver) seenPart(e string, rd read) string {
	st, ok := r.seen[e]
	if !ok {
		return r.part(e, rd) // not looked up through look
	}
	return partOf(st, st.EntityID != "", rd)
}

// runJinja has Home Assistant render a Jinja2 template, which reports each
// result as what it reads changes (jinjaResult). It is sent the variables
// it names, as LCARdS sends them: variables, entity (its entity's id) and
// config; a change of a variable that is a template's result runs this
// again, which subscribes again with it.
func (r *Resolver) runJinja(id string, rn *run) {
	renderer, ok := r.src.(ha.TemplateRenderer)
	if !ok {
		r.jinjaResult(id, rn, ha.TemplateResult{Error: "Jinja2 templates need Home Assistant to render them"})
		return
	}
	reads := map[string]read{}
	vars := r.jinjaVars(rn.t, reads)
	b, _ := json.Marshal(vars)
	key := string(b)
	r.mu.Lock()
	if r.runs[id] != rn {
		r.mu.Unlock()
		return
	}
	r.keepReads(id, rn, reads)
	if rn.cancel != nil && rn.sent == key {
		r.mu.Unlock()
		return
	}
	old := rn.cancel
	rn.cancel, rn.sent = nil, key
	first := !rn.ran
	r.mu.Unlock()
	if old != nil {
		old()
	}
	cancel := renderer.RenderTemplate(rn.t.Source, vars, func(res ha.TemplateResult) { r.jinjaResult(id, rn, res) })
	r.mu.Lock()
	if r.runs[id] != rn || rn.sent != key {
		r.mu.Unlock()
		cancel()
		return
	}
	rn.cancel = cancel
	r.mu.Unlock()
	if first {
		time.AfterFunc(r.FirstWait, func() {
			r.mu.Lock()
			late := !rn.ran
			r.mu.Unlock()
			if late {
				r.jinjaResult(id, rn, ha.TemplateResult{Error: fmt.Sprintf("Home Assistant gave no result in %s", r.FirstWait)})
			}
		})
	}
}

// jinjaVars are the variables a Jinja2 template names, noting in reads the
// variables' templates it reads.
func (r *Resolver) jinjaVars(t site.Template, reads map[string]read) map[string]any {
	vars := map[string]any{}
	if names(t.Source, "variables") && len(t.Vars) > 0 {
		vs := map[string]any{}
		for k, v := range t.Vars {
			if v.Template == nil {
				vs[k] = v.Value
				continue
			}
			vid := ID(*v.Template)
			reads[vid] = read{State: true}
			st, _ := r.look(vid)
			vs[k] = st.State
		}
		vars["variables"] = vs
	}
	if t.Entity != "" && names(t.Source, "entity") {
		vars["entity"] = t.Entity
		if site.IsMirror(t.Entity) { // a templated entity: the one it names now
			reads[t.Entity] = read{Attributes: []string{MirrorAttr}}
			st, _ := r.look(t.Entity)
			vars["entity"] = Mirrored(st)
		}
	}
	if names(t.Source, "config") {
		vars["config"] = map[string]any{}
	}
	return vars
}

// names reports whether a template's text has word as a word, as LCARdS
// decides which variables to send.
func names(src, word string) bool {
	for i := 0; ; {
		j := strings.Index(src[i:], word)
		if j < 0 {
			return false
		}
		j += i
		before := j == 0 || !isWord(src[j-1])
		after := j+len(word) == len(src) || !isWord(src[j+len(word)])
		if before && after {
			return true
		}
		i = j + 1
	}
}

func isWord(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// keepReads makes reads what a run read, for its changes to run it again.
// r.mu is held.
func (r *Resolver) keepReads(id string, rn *run, reads map[string]read) {
	rn.reads, rn.parts = map[string]read{}, map[string]string{}
	for e, rd := range reads {
		rn.reads[e] = rd
		rn.parts[e] = r.seenPart(e, rd)
	}
	r.refollow()
	r.stale(id, rn, time.Now())
}

// jinjaResult sets a Jinja2 template's result as Home Assistant reports
// it: a value, or an error, which keeps the value it had.
func (r *Resolver) jinjaResult(id string, rn *run, res ha.TemplateResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.runs[id] != rn {
		return
	}
	old, _ := r.store.Get(id)
	st := ha.State{EntityID: id, State: old.State, LastUpdated: time.Now()}
	if res.Error == "" {
		st.State = res.Value
	} else {
		st.Attributes = map[string]any{"error": res.Error}
		if old.Attributes["error"] != res.Error {
			r.log.Warn("template failed; its value stays as it was", "line", rn.t.Line, "error", res.Error)
		}
	}
	r.setResult(st, old)
	rn.lastRun = st.LastUpdated
	if !rn.ran {
		rn.ran = true
		close(rn.first)
	}
}

// setResult sets a template's result, old its last, and tells OnError of
// a change of its error.
func (r *Resolver) setResult(st, old ha.State) {
	r.store.Set(st)
	if Error(st) != Error(old) && r.OnError != nil {
		go r.OnError(st.EntityID)
	}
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
		st, ok := r.look(e)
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
				fmt.Fprint(&b, v)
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
		st, _ := r.look(id)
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
				if IsID(id) && !site.IsMirror(id) {
					return "", nil
				}
				st, ok := r.look(id)
				if !ok {
					return "", nil
				}
				// its attributes come when read (dlcarsAttrs)
				eid := st.EntityID
				if site.IsMirror(id) { // a templated entity: the entity it names
					eid = Mirrored(st)
				}
				b, err := json.Marshal(map[string]any{"entity_id": eid, "state": st.State, "last_updated": st.LastUpdated})
				return string(b), err
			}); err != nil {
				return err
			}
			if err := vm.RegisterHostFunc("dlcarsAttrs", func(args []any) (any, error) {
				id, _ := args[0].(string)
				if IsID(id) && !site.IsMirror(id) {
					return "", nil
				}
				st, ok := r.look(id)
				if !ok {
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
				st, ok := r.look(id)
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
