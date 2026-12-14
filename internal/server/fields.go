package server

import (
	"context"
	"fmt"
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
// and why the last one wasn't, by result id.
type fieldState struct {
	mu   sync.Mutex
	good map[string]string // id|kind → the last good result
	bad  map[string]string // id → why its result can't be used
}

// fieldValue is the result of a setting's template t, for site.Value: a
// result that isn't what the setting takes (a color that isn't one)
// gives the last good one, or none, and shows in the Core. A Jinja2
// template Home Assistant can't render shows its text in a setting of
// text (decision 6a).
func (s *Server) fieldValue(key string, t site.Template, k site.Kind) (string, bool) {
	id := tpl.ID(t)
	st, ok := s.src.State(id)
	if !ok || (st.State == "" && tpl.Error(st) != "") {
		if t.Syntax == site.SyntaxJinja && k == site.KindText {
			return t.Source, true
		}
		return "", false
	}
	gk := id + "|" + k.String()
	f := &s.fields
	if err := site.Check(k, st.State); err != nil {
		f.mu.Lock()
		good, had := f.good[gk]
		f.mu.Unlock()
		s.fieldBad(id, fmt.Sprintf("%s: the template gave %s", key, err))
		return good, had
	}
	f.mu.Lock()
	if f.good == nil {
		f.good = map[string]string{}
	}
	f.good[gk] = st.State
	f.mu.Unlock()
	s.fieldBad(id, "")
	return st.State, true
}

// fieldBad notes why a result can't be used ("" for it can), showing a
// change in the Core.
func (s *Server) fieldBad(id, why string) {
	f := &s.fields
	f.mu.Lock()
	if f.bad == nil {
		f.bad = map[string]string{}
	}
	old := f.bad[id]
	if why == "" {
		delete(f.bad, id)
	} else {
		f.bad[id] = why
	}
	f.mu.Unlock()
	if old != why {
		go s.templateFailed(id)
	}
}

// fieldWhy is why a result can't be used, or "".
func (s *Server) fieldWhy(id string) string {
	s.fields.mu.Lock()
	defer s.fields.mu.Unlock()
	return s.fields.bad[id]
}

// resolveElem is an element with its templates' results. Results that
// make it one the site file couldn't load leave it as the file gives it,
// and show in the Core.
func (s *Server) resolveElem(e site.Elem) site.Elem {
	if len(e.Fields) == 0 {
		return e
	}
	out, probs := e.Resolve(s.fieldValue)
	if len(probs) > 0 {
		for _, t := range e.Fields {
			s.fieldBad(tpl.ID(t), "the templates' results don't make an item: "+probs[0])
		}
	}
	return out
}

// awaitTemplates waits, up to firstResults, for the site's templates'
// first results, so a page is drawn with them.
func (s *Server) awaitTemplates(ctx context.Context, ix *index) {
	if len(ix.fieldIDs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, firstResults)
	defer cancel()
	for _, id := range ix.fieldIDs {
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
	for _, le := range ix.elemByID {
		for _, id := range ids(le.Elem.Fields) {
			ix.elemsByEntity[id] = append(ix.elemsByEntity[id], le)
		}
	}
	for cid, elems := range ix.cascadeByID {
		var fss []site.Fields
		for _, e := range elems {
			fss = append(fss, e.Fields)
		}
		for _, id := range ids(fss...) {
			ix.cascadesByEnt[id] = append(ix.cascadesByEnt[id], cid)
		}
	}
	for _, c := range st.Controls {
		fss := []site.Fields{c.Fields}
		for _, l := range ix.looks[c.ID] {
			fss = append(fss, l.Fields)
		}
		for _, id := range ids(fss...) {
			ix.controlsByEnt[id] = append(ix.controlsByEnt[id], c)
		}
	}
	for sid, b := range ix.stateButtons {
		for _, id := range ids(b.Fields, b.Look.Fields) {
			ix.stateSlots[id] = append(ix.stateSlots[id], sid)
		}
	}
}
