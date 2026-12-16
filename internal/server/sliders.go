package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html/template"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/slider"
	"github.com/adejong5/dlcars/internal/tpl"
)

// sliderEngines is how many sliders are drawn at once, each on its own
// JavaScript engine (internal/slider).
const sliderEngines = 2

// The slider size when the browser doesn't say.
const sliderWidth, sliderHeight = 400, 80

// sliderView is a slider section's place on its page: the box the browser
// fills by asking for the slider at its size (frame.html adds the size).
type sliderView struct {
	ID     string
	Height string // CSS length
	Width  string // CSS length; "": the column's
}

// sliderPart is a slider's drawing, and with its first its control: what
// the page draws over the drawing to set the value.
type sliderPart struct {
	ID       string
	HTML     template.HTML // the card's own markup
	Value    float64
	Fraction *float64
	Control  *slider.Control // nil: the drawing alone, or a locked slider
	// Entity is a templated entity's: the one it was drawn with, which a
	// move sets; "" for a slider whose entity is written.
	Entity string
}

// sliderPage is the page a slider is on, relative to the document's base:
// its id less its "-slider<n>".
func sliderPage(id string) string {
	if i := strings.LastIndex(id, "-slider"); i > 0 {
		return id[:i]
	}
	return id
}

// sliderRequest is a site's slider's drawing request at the size the
// browser gives (w and h).
func (s *Server) sliderRequest(r *http.Request, siteName, id string, sl *site.Slider) slider.Request {
	width, _ := strconv.Atoi(r.FormValue("w"))
	height, _ := strconv.Atoi(r.FormValue("h"))
	s.awaitTemplates(r.Context(), sliderTpls(sl))
	req := slider.Request{Config: s.sliderConfig(id, sl), Width: fitSize(width, sliderWidth), Height: fitSize(height, sliderHeight),
		Vars: s.alertVarsFor(s.pageTheme(r.Context(), siteName, sliderPage(id)), s.shownAlert(r, siteName)), ID: id, Page: sliderPage(id)}
	if e := s.sliderEntity(sl, r.FormValue("e")); e != sl.Entity {
		req.Config = maps.Clone(req.Config)
		req.Config["entity"] = e
	}
	req.State, req.States = s.sliderStates(siteName, id, sl, r.FormValue("e"))
	return req
}

// sliderTpls are the ids of a slider's templates' results (site.Slider's
// Fields).
func sliderTpls(sl *site.Slider) []string {
	var ids []string
	for _, t := range sl.Fields.Templates() {
		ids = append(ids, tpl.ID(t))
	}
	return ids
}

// sliderConfig is a slider's config with its templates' results
// (site.Slider's Resolved); results its settings can't take show in the
// Core.
func (s *Server) sliderConfig(id string, sl *site.Slider) map[string]any {
	if len(sl.Fields) == 0 {
		return sl.Config
	}
	d := s.drawing("slider " + id)
	defer d.done()
	cfg, probs := sl.Resolved(d.value)
	for _, p := range probs {
		// each problem against the settings it names: control.step, or
		// control (its min and max)
		at, _, _ := strings.Cut(p, ":")
		for k, t := range sl.Fields {
			if k == at || strings.HasPrefix(k, at+".") {
				d.note(tpl.ID(t), "the templates' results don't make a slider: "+p)
			}
		}
	}
	return cfg
}

// sliderEntity is the entity a slider is drawn with and sets: its own, or
// for a templated entity, the one drawn (if its template named it lately)
// or else the one it names now.
func (s *Server) sliderEntity(sl *site.Slider, drawn string) string {
	if sl.EntityTpl == nil {
		return sl.Entity
	}
	st, _ := s.src.State(sl.Entity)
	e := tpl.Mirrored(st)
	if drawn != "" && drawn != e && s.wasDrawn(sl.Entity, drawn) {
		e = drawn
	}
	return e
}

// sliderStates are the states a site's slider is drawn with: its entity's
// (nil while unknown), and of each other entity it reads, what it reads of
// it, for those known: of those its settings name, what they read
// (site.Slider's Reads); of those its drawings asked for, what they read
// (sliderReads), all of it until a drawing was given it. A change to
// anything else of theirs leaves the drawing as it is.
func (s *Server) sliderStates(siteName, id string, sl *site.Slider, drawn string) (*slider.State, map[string]slider.State) {
	var own *slider.State
	if st, ok := s.src.State(s.sliderEntity(sl, drawn)); ok {
		own = &slider.State{State: st.State, Attributes: st.Attributes}
	}
	var others map[string]slider.State
	add := func(e string, rd site.SliderRead) {
		st, ok := s.src.State(e)
		if !ok {
			return
		}
		if others == nil {
			others = map[string]slider.State{}
		}
		others[e] = readOf(slider.State{State: st.State, Attributes: st.Attributes}, rd)
	}
	for _, e := range sl.States {
		add(e, sl.Reads[e])
	}
	for _, e := range s.sliderReads.of(siteName, id) {
		if _, named := sl.Reads[e]; named || slices.Contains(sl.States, e) {
			continue
		}
		rd, ok := s.sliderReads.read(siteName, id, e)
		if !ok {
			rd = site.SliderRead{All: true}
		}
		add(e, rd)
	}
	return own, others
}

// entityOf is the entity req draws: its config's.
func entityOf(req slider.Request, sl *site.Slider) string {
	if e, ok := req.Config["entity"].(string); ok {
		return e
	}
	return sl.Entity
}

// readOf is the part of an entity's state rd reads.
func readOf(st slider.State, rd site.SliderRead) slider.State {
	if rd.All {
		return st
	}
	o := slider.State{Attributes: map[string]any{}}
	if rd.State {
		o.State = st.State
	}
	for _, a := range rd.Attributes {
		if v, ok := st.Attributes[a]; ok {
			o.Attributes[a] = v
		}
	}
	return o
}

// learnedPart is states, a site's slider's drawing's, with each entity its
// drawings asked for cut to what they read of it (sliderReads), as
// sliderStates gives it now: the states of the request the next console
// makes while nothing changes.
func (s *Server) learnedPart(siteName, id string, states map[string]slider.State) map[string]slider.State {
	var out map[string]slider.State
	for _, e := range s.sliderReads.of(siteName, id) {
		st, ok := states[e]
		if !ok {
			continue
		}
		rd, ok := s.sliderReads.read(siteName, id, e)
		if !ok || rd.All {
			continue
		}
		if out == nil {
			out = maps.Clone(states)
		}
		out[e] = readOf(st, rd)
	}
	if out == nil {
		return states
	}
	return out
}

// sliderPrint is a digest of the states a site's slider is drawn with
// (sliderStates), and of its templates' results: a change that leaves them
// as they were doesn't change the drawing.
func (s *Server) sliderPrint(siteName, id string, sl *site.Slider) [32]byte {
	own, others := s.sliderStates(siteName, id, sl, "")
	var cfg map[string]any
	if len(sl.Fields) > 0 {
		cfg = s.sliderConfig(id, sl)
	}
	b, _ := json.Marshal([]any{own, others, cfg})
	return sha256.Sum256(b)
}

// serveSlider answers a slider's request with its drawing and control, or a
// note when it can't be drawn.
func (s *Server) serveSlider(w http.ResponseWriter, r *http.Request, siteName, id string, sl *site.Slider) {
	req := s.sliderRequest(r, siteName, id, sl)
	res, err := s.keptSliderDraw(r.Context(), siteName, id, sl, req)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err != nil {
		fmt.Fprint(w, `<span class="chart-empty">NO DATA</span>`)
		return
	}
	part := sliderPart{ID: id, HTML: template.HTML(res.HTML), Value: res.Value, Fraction: res.Fraction, Control: res.Control}
	if sl.EntityTpl != nil {
		e := entityOf(req, sl)
		part.Entity = e
		st, _ := s.src.State(sl.Entity)
		if e == tpl.Mirrored(st) {
			s.drew(sl.Entity, st)
		}
	}
	if err := s.render.Fragment(w, "slider-drawn", part); err != nil {
		s.log.Error("render slider", "err", err)
	}
}

// drawSlider draws a site's slider, logging what LCARdS finds in its
// config, and returns the request it was drawn for. When the drawing asked
// for an entity it wasn't given and hadn't asked for before (a template that
// builds an id), the slider reads it from then on (sliderReads); when that
// is one Home Assistant has, or the drawing read more of one than it was
// given, the slider is drawn again with them.
func (s *Server) drawSlider(ctx context.Context, siteName, id string, sl *site.Slider, req slider.Request) (*slider.Result, slider.Request, error) {
	res, err := s.sliders.Draw(ctx, req)
	if err != nil {
		s.log.Error("draw slider", "slider", id, "err", err)
		return nil, req, err
	}
	if s.learnSliderReads(siteName, id, sl, res) {
		next := req
		_, next.States = s.sliderStates(siteName, id, sl, entityOf(req, sl))
		a, _ := json.Marshal(req.States)
		b, _ := json.Marshal(next.States)
		if string(a) != string(b) {
			if res, err = s.sliders.Draw(ctx, next); err != nil {
				s.log.Error("draw slider", "slider", id, "err", err)
				return nil, next, err
			}
			req = next
			s.learnSliderReads(siteName, id, sl, res) // what it read of them
		}
	}
	for _, e := range res.Errors {
		s.log.Warn("slider config", "slider", id, "lcards", e)
	}
	return res, req, nil
}

// handleSlider sets a slider's entity to the value the page sends (v), or to
// where its overlay was touched (x and y, fractions of its box, with prev,
// a ring's last fraction), with LCARdS's service call, and answers with the
// slider drawn at that value.
func (s *Server) handleSlider(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	siteName, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	sl, ok := ix.sliderByID[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	req := s.sliderRequest(r, siteName, id, sl)
	req.Send = true
	num := func(k string) (float64, bool) {
		f, err := strconv.ParseFloat(r.FormValue(k), 64)
		return f, err == nil
	}
	if v, ok := num("v"); ok {
		req.Value = &v
	} else if x, ok := num("x"); ok {
		y, _ := num("y")
		req.Point = &slider.Point{X: x, Y: y}
		if p, ok := num("prev"); ok {
			req.Point.Prev = &p
		}
	} else {
		http.Error(w, "no value", http.StatusBadRequest)
		return
	}
	res, _, err := s.drawSlider(context.Background(), siteName, id, sl, req) // a change the user made: drawn and set even if the browser goes
	if err != nil {
		http.Error(w, "slider error", http.StatusInternalServerError)
		return
	}
	c := res.Call
	if c == nil {
		http.Error(w, "this slider only shows its value", http.StatusConflict)
		return
	}
	// LCARdS's call, for the slider's own entity only
	entity, _ := c.Data["entity_id"].(string)
	if own := entityOf(req, sl); entity != own || c.Domain != strings.SplitN(own, ".", 2)[0] {
		s.log.Error("slider call", "slider", id, "domain", c.Domain, "entity", entity)
		http.Error(w, "slider error", http.StatusInternalServerError)
		return
	}
	data := make(map[string]any, len(c.Data))
	for k, v := range c.Data {
		if k != "entity_id" {
			data[k] = v
		}
	}
	if err := s.src.CallService(c.Domain, c.Service, data, map[string]any{"entity_id": entity}); err != nil {
		s.log.Error("call service", "entity", entity, "err", err)
		http.Error(w, "service call failed", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	part := sliderPart{ID: id, HTML: template.HTML(res.HTML), Value: res.Value, Fraction: res.Fraction}
	if err := s.render.Fragment(w, "slider-draw", part); err != nil {
		s.log.Error("render slider", "err", err)
	}
}

// learnSliderReads adds to what a site's slider reads the entities its
// drawing asked for (slider.Result's Missing), less those its settings name
// (asked for while Home Assistant doesn't have them), and what the drawing
// read of those (slider.Result's Reads); it drops those it learned that the
// drawing didn't ask for. It reports whether the slider
// should be drawn again: it learned an entity Home Assistant has, or the
// drawing read more of one than it was given. In mock mode a new entity
// takes the slider's range, as the entities its settings name do.
func (s *Server) learnSliderReads(siteName, id string, sl *site.Slider, res *slider.Result) bool {
	var ids []string
	for _, e := range res.Missing {
		if e != sl.Entity && !slices.Contains(sl.States, e) {
			ids = append(ids, e)
		}
	}
	// It stops following those the drawing didn't ask for.
	asked := slices.Concat(res.Missing, slices.Collect(maps.Keys(res.Reads)))
	s.sliderReads.keep(siteName, id, asked)
	var reads map[string]site.SliderRead
	for e, rd := range res.Reads {
		if e == sl.Entity || slices.Contains(sl.States, e) {
			continue
		}
		if reads == nil {
			reads = map[string]site.SliderRead{}
		}
		reads[e] = site.SliderRead{All: rd.All, State: rd.State, Attributes: rd.Attributes}
	}
	if len(ids) == 0 && len(reads) == 0 {
		return false
	}
	fresh, grown := s.sliderReads.learn(siteName, id, ids, reads)
	if h, ok := s.ha.(ha.RangeHinter); ok && len(fresh) > 0 {
		if lo, hi, ok := sliderRange(sl); ok {
			for _, e := range fresh {
				h.HintRange(e, lo, hi)
			}
		}
	}
	for _, e := range fresh {
		if _, ok := s.src.State(e); ok {
			return true
		}
	}
	return grown
}
