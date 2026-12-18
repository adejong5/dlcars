package server

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// Templated settings (#85): an item's, a control's or an entity button's
// setting written as a template shows its template's result, which the
// resolver keeps as a state (tpl.<hash>). The index maps that state to
// the elements that show it, as it maps an entity's, so a new result
// redraws them on the streams.

// firstResults is how long a page waits for its templates' first results
// before it is drawn with the site file's values in their place.
const firstResults = time.Second

// fieldState is what the server remembers of templated settings'
// results: the last result each gave that was what its setting takes,
// and why the last one wasn't, for each thing drawn with it (its owner:
// an item, a control's look, an entity button), so that one that can use
// it and one that can't don't take turns at the Core.
type fieldState struct {
	mu   sync.Mutex
	good map[string]string            // id|kind → the last good result
	bad  map[string]map[string]string // id → owner → why its result can't be used
}

// fieldDraw is one drawing of an owner with its templates' results: what
// it found wrong with each, noted once it is drawn (done), and whether a
// text shows a Jinja2 template's own text for want of a result (waiting),
// which dims the owner.
type fieldDraw struct {
	s       *Server
	owner   string
	why     map[string]string // id → why, or "" for nothing
	waiting bool
}

func (s *Server) drawing(owner string) *fieldDraw {
	return &fieldDraw{s: s, owner: owner, why: map[string]string{}}
}

// note keeps the first thing found wrong with a result in this drawing.
func (d *fieldDraw) note(id, why string) {
	if d.why[id] == "" {
		d.why[id] = why
	}
}

// done notes what the drawing found, showing a change in the Core.
func (d *fieldDraw) done() {
	for id, why := range d.why {
		d.s.fieldBad(id, d.owner, why)
	}
}

// value is the result of a setting's template t, for site.Value: a
// result that isn't what the setting takes (a color that isn't one)
// gives the last good one, or none, and shows in the Core. A Jinja2
// template with no result yet, which Home Assistant can't render (offline,
// in mock mode, or not yet), shows its text in a setting of text, and the
// drawing is waiting (decision 6a).
func (d *fieldDraw) value(key string, t site.Template, k site.Kind) (string, bool) {
	id := tpl.ID(t)
	st, ok := d.s.src.State(id)
	if !ok || (st.State == "" && tpl.Error(st) != "") {
		if t.Syntax == site.SyntaxJinja && k == site.KindText {
			d.waiting = true
			return t.Source, true
		}
		return "", false
	}
	gk := id + "|" + k.String()
	f := &d.s.fields
	if err := site.Check(k, st.State); err != nil {
		f.mu.Lock()
		good, had := f.good[gk]
		f.mu.Unlock()
		d.note(id, fmt.Sprintf("%s: the template gave %s", key, err))
		return good, had
	}
	f.mu.Lock()
	if f.good == nil {
		f.good = map[string]string{}
	}
	f.good[gk] = st.State
	f.mu.Unlock()
	d.note(id, "")
	return st.State, true
}

// fieldBad notes why a result can't be used by owner ("" for it can),
// showing a change in the Core.
func (s *Server) fieldBad(id, owner, why string) {
	f := &s.fields
	f.mu.Lock()
	old := f.whyLocked(id)
	if why == "" {
		delete(f.bad[id], owner)
		if len(f.bad[id]) == 0 {
			delete(f.bad, id)
		}
	} else {
		if f.bad == nil {
			f.bad = map[string]map[string]string{}
		}
		if f.bad[id] == nil {
			f.bad[id] = map[string]string{}
		}
		f.bad[id][owner] = why
	}
	now := f.whyLocked(id)
	f.mu.Unlock()
	if old != now {
		go s.templateFailed(id)
	}
}

// forget drops what was found wrong with the results ids, for the owners
// on the pages a new build changed (re).
func (f *fieldState) forget(ids []string, re rebuild) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		if re.all {
			delete(f.bad, id)
			continue
		}
		maps.DeleteFunc(f.bad[id], func(owner, _ string) bool { return re.gone(ownerID(owner)) })
		if len(f.bad[id]) == 0 {
			delete(f.bad, id)
		}
	}
}

// fieldWhy is why a result can't be used, or "".
func (s *Server) fieldWhy(id string) string {
	s.fields.mu.Lock()
	defer s.fields.mu.Unlock()
	return s.fields.whyLocked(id)
}

// whyLocked is why a result can't be used: its first owner's reason, by
// owner, so that it is the same each time.
func (f *fieldState) whyLocked(id string) string {
	owners := f.bad[id]
	if len(owners) == 0 {
		return ""
	}
	return owners[slices.Min(slices.Collect(maps.Keys(owners)))]
}

// resolveElem is an element with its templates' results; slot is where
// it is drawn. Results that make it one the site file couldn't load leave
// it as the file gives it, and show in the Core. waiting is whether a text
// shows a Jinja2 template's own text (fieldDraw).
func (s *Server) resolveElem(slot string, e site.Elem) (out site.Elem, waiting bool) {
	if len(e.Fields) == 0 {
		return e, false
	}
	d := s.drawing("item " + slot)
	defer d.done()
	out, probs := e.Resolve(d.value)
	if len(probs) > 0 {
		for _, t := range e.Fields {
			d.note(tpl.ID(t), "the templates' results don't make an item: "+probs[0])
		}
	}
	return out, d.waiting
}

// resolveControl is a control in a look (its number n) with their
// templates' results, and whether its name shows a Jinja2 template's own
// text (fieldDraw).
func (s *Server) resolveControl(c site.Control, l site.ButtonLook, n int) (site.Control, site.ButtonLook, bool) {
	d := s.drawing(fmt.Sprintf("control %s %d", c.ID, n))
	defer d.done()
	c, l = c.Resolve(d.value), l.Resolve(d.value)
	return c, l, d.waiting
}

// resolveButton is an entity button with its templates' results, and
// whether a text shows a Jinja2 template's own text (fieldDraw).
func (s *Server) resolveButton(b stateButton) (stateButton, bool) {
	d := s.drawing("button " + b.StateID)
	defer d.done()
	b.Button, b.Look = b.Button.Resolve(d.value), b.Look.Resolve(d.value)
	return b, d.waiting
}

// awaitTemplates waits, up to firstResults, for the first results ids
// (a page's), so a page is drawn with them.
func (s *Server) awaitTemplates(ctx context.Context, ids []string) {
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, firstResults)
	defer cancel()
	for _, id := range ids {
		if _, ok := s.tpl.Get(ctx, id); !ok && ctx.Err() != nil {
			return
		}
	}
}

// indexFields adds the templates of the site's settings to the index:
// each result to the elements that show it, as an entity's.
func (ix *index) indexFields(st *site.Site) {
	ix.fieldTpls = map[string]site.Template{}
	for _, t := range st.Templates() {
		ts := []site.Template{t}
		if t.Of != nil { // a templated entity's template shows its own problems
			ts = append(ts, *t.Of)
		}
		for _, t := range ts {
			if _, ok := ix.fieldTpls[tpl.ID(t)]; !ok {
				ix.fieldTpls[tpl.ID(t)] = t
				ix.fieldIDs = append(ix.fieldIDs, tpl.ID(t))
			}
		}
	}
	for _, p := range st.Pages {
		for _, id := range themeFollows(p.Theme) {
			delete(ix.fieldTpls, id) // a theme shows its own problems
		}
	}
	for _, id := range themeFollows(st.Theme) {
		delete(ix.fieldTpls, id)
	}
	ids := func(fss ...site.Fields) []string {
		var out []string
		seen := map[string]bool{}
		for _, fs := range fss {
			for _, t := range fs {
				if id := tpl.ID(t); !seen[id] {
					seen[id] = true
					out = append(out, id)
				}
			}
		}
		return out
	}
	ix.slotTpls = map[string][]string{}
	page := map[string][]string{} // by page; "" every page
	// slot notes a slot's templates, mirrors its templated entities (which
	// it already follows as its entities): a page waits for their first
	// results, and a stream holds the slot while they are pending.
	slot := func(kind, sid, pg string, tids []string, mirrors ...*site.Template) {
		for _, m := range mirrors {
			if m != nil && !slices.Contains(tids, m.ID()) {
				tids = append(tids, m.ID())
			}
		}
		if len(tids) > 0 {
			ix.slotTpls[slotKey(kind, sid)] = tids
			page[pg] = append(page[pg], tids...)
		}
	}
	for _, le := range ix.elemByID {
		tids := ids(le.Elem.Fields)
		for _, id := range tids {
			ix.elemsByEntity[id] = append(ix.elemsByEntity[id], le)
		}
		slot("e", le.ID, ix.pageOf[le.ID], tids, le.Elem.EntityTpl)
	}
	for cid, elems := range ix.cascadeByID {
		var fss []site.Fields
		var mirrors []*site.Template
		for _, e := range elems {
			fss = append(fss, e.Fields)
			mirrors = append(mirrors, e.EntityTpl)
		}
		tids := ids(fss...)
		for _, id := range tids {
			ix.cascadesByEnt[id] = append(ix.cascadesByEnt[id], cid)
		}
		slot("c", cid, ix.pageOf[cid], tids, mirrors...)
	}
	for _, c := range st.Controls {
		fss := []site.Fields{c.Fields}
		for _, l := range ix.looks[c.ID] {
			fss = append(fss, l.Fields)
		}
		tids := ids(fss...)
		for _, id := range tids {
			ix.controlsByEnt[id] = append(ix.controlsByEnt[id], c)
		}
		slot("k", c.ID, "", tids, c.EntityTpl)
	}
	for sid, b := range ix.stateButtons {
		tids := ids(b.Fields, b.Look.Fields)
		for _, id := range tids {
			ix.stateSlots[id] = append(ix.stateSlots[id], sid)
		}
		slot("s", sid, "", tids, b.EntityTpl)
	}
	for _, ps := range ix.pageSlots {
		slot("t", ps.ID, ps.Page, ps.Tids)
	}
	for id := range ix.overlayTexts { // the alert overlay's, over every page
		page[""] = append(page[""], id)
	}
	ix.pageTpls = map[string][]string{}
	for _, p := range st.Pages {
		all := slices.Concat(page[p.Slug], page[""])
		slices.Sort(all)
		ix.pageTpls[p.Slug] = slices.Compact(all)
	}
}

// drawnFor is how long a press may act on an entity a templated entity
// named when its button was drawn, rather than the one it names now.
const drawnFor = time.Minute

// drawnState is the entities templated entities have named on the
// consoles' buttons, and when they last did: a press acts on the entity
// its button was drawn with, but only one its template named.
type drawnState struct {
	mu sync.Mutex
	at map[string]map[string]time.Time // mirror → entity → when last drawn
}

// drew notes that a button of the mirror id was drawn with st, and
// returns the entity it names; "" for an entity written as an id.
func (s *Server) drew(id string, st ha.State) string {
	if !site.IsMirror(id) {
		return ""
	}
	e := tpl.Mirrored(st)
	if e == "" {
		return ""
	}
	d := &s.drawn
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.at == nil {
		d.at = map[string]map[string]time.Time{}
	}
	now := time.Now()
	m := d.at[id]
	if m == nil {
		m = map[string]time.Time{}
		d.at[id] = m
	}
	m[e] = now
	for k, t := range m {
		if now.Sub(t) > drawnFor {
			delete(m, k)
		}
	}
	return e
}

// wasDrawn reports whether the mirror id named entity on a button drawn
// in the last drawnFor.
func (s *Server) wasDrawn(id, entity string) bool {
	s.drawn.mu.Lock()
	defer s.drawn.mu.Unlock()
	t, ok := s.drawn.at[id][entity]
	return ok && time.Since(t) <= drawnFor
}

// awaitPending waits, up to holdLimit, while any of the templates ids
// will run for a change they haven't run for (Resolver.Pending, which
// runs them first): a press acts with the states as they are. A Jinja2
// template's new result comes from Home Assistant when it comes.
func (s *Server) awaitPending(ctx context.Context, ids []string) {
	ctx, cancel := context.WithTimeout(ctx, holdLimit)
	defer cancel()
	for {
		ran := s.tpl.Ran() // before Pending, so as not to miss the run
		if !s.tpl.Pending(ids) {
			return
		}
		select {
		case <-ran:
		case <-ctx.Done():
			return
		}
	}
}

// pressed is the control a press acts with: a templated entity's the
// entity its button was drawn with (drawn, if its template named it
// lately) or else the one it names now, and its perform-action's
// templates' results, waiting up to firstResults for the first ones.
func (s *Server) pressed(ctx context.Context, c site.Control, st ha.State, drawn string) (site.Control, error) {
	if c.EntityTpl != nil {
		e := tpl.Mirrored(st)
		if drawn != "" && drawn != e && s.wasDrawn(c.Entity, drawn) {
			e = drawn
		}
		if e == "" {
			return c, fmt.Errorf("its entity's template names no entity yet")
		}
		c.Entity = e
		if c.Press == site.PressToggle {
			c.Domain, _, _ = strings.Cut(e, ".")
		}
	}
	if len(c.Call) == 0 {
		return c, nil
	}
	var ids []string
	for _, t := range c.Call {
		ids = append(ids, tpl.ID(t))
	}
	s.awaitTemplates(ctx, ids)
	s.awaitPending(ctx, ids)
	return c.Resolved(func(key string, t site.Template) (string, bool) {
		st, ok := s.src.State(tpl.ID(t))
		if !ok || st.State == "" && tpl.Error(st) != "" {
			return "", false
		}
		return st.State, true
	})
}
