package server

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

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
// it found wrong with each, noted once it is drawn (done).
type fieldDraw struct {
	s     *Server
	owner string
	why   map[string]string // id → why, or "" for nothing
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
// template Home Assistant can't render shows its text in a setting of
// text (decision 6a).
func (d *fieldDraw) value(key string, t site.Template, k site.Kind) (string, bool) {
	id := tpl.ID(t)
	st, ok := d.s.src.State(id)
	if !ok || (st.State == "" && tpl.Error(st) != "") {
		if t.Syntax == site.SyntaxJinja && k == site.KindText {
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

// forget drops what was found wrong with the results ids.
func (f *fieldState) forget(ids []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, id := range ids {
		delete(f.bad, id)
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
// it as the file gives it, and show in the Core.
func (s *Server) resolveElem(slot string, e site.Elem) site.Elem {
	if len(e.Fields) == 0 {
		return e
	}
	d := s.drawing("item " + slot)
	defer d.done()
	out, probs := e.Resolve(d.value)
	if len(probs) > 0 {
		for _, t := range e.Fields {
			d.note(tpl.ID(t), "the templates' results don't make an item: "+probs[0])
		}
	}
	return out
}

// resolveControl is a control in a look (its number n) with their
// templates' results.
func (s *Server) resolveControl(c site.Control, l site.ButtonLook, n int) (site.Control, site.ButtonLook) {
	d := s.drawing(fmt.Sprintf("control %s %d", c.ID, n))
	defer d.done()
	return c.Resolve(d.value), l.Resolve(d.value)
}

// resolveButton is an entity button with its templates' results.
func (s *Server) resolveButton(b stateButton) stateButton {
	d := s.drawing("button " + b.StateID)
	defer d.done()
	b.Button, b.Look = b.Button.Resolve(d.value), b.Look.Resolve(d.value)
	return b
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
		if _, ok := ix.fieldTpls[tpl.ID(t)]; !ok {
			ix.fieldTpls[tpl.ID(t)] = t
			ix.fieldIDs = append(ix.fieldIDs, tpl.ID(t))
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
	slot := func(kind, sid, pg string, tids []string) {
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
		slot("e", le.ID, ix.pageOf[le.ID], tids)
	}
	for cid, elems := range ix.cascadeByID {
		var fss []site.Fields
		for _, e := range elems {
			fss = append(fss, e.Fields)
		}
		tids := ids(fss...)
		for _, id := range tids {
			ix.cascadesByEnt[id] = append(ix.cascadesByEnt[id], cid)
		}
		slot("c", cid, ix.pageOf[cid], tids)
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
		slot("k", c.ID, "", tids)
	}
	for sid, b := range ix.stateButtons {
		tids := ids(b.Fields, b.Look.Fields)
		for _, id := range tids {
			ix.stateSlots[id] = append(ix.stateSlots[id], sid)
		}
		slot("s", sid, "", tids)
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
