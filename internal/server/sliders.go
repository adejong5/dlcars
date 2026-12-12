package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/slider"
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
}

// sliderPage is the page a slider is on, relative to the document's base:
// its id less its "-slider<n>".
func sliderPage(id string) string {
	if i := strings.LastIndex(id, "-slider"); i > 0 {
		return id[:i]
	}
	return id
}

// sliderRequest is a slider's drawing request at the size the browser
// gives (w and h).
func (s *Server) sliderRequest(r *http.Request, id string, sl *site.Slider) slider.Request {
	width, _ := strconv.Atoi(r.FormValue("w"))
	height, _ := strconv.Atoi(r.FormValue("h"))
	req := slider.Request{Config: sl.Config, Width: fitSize(width, sliderWidth), Height: fitSize(height, sliderHeight),
		Vars: s.alertVarsFor(s.pageTheme(r.Context(), r.PathValue("site"), sliderPage(id)), s.shownAlert(r, r.PathValue("site"))), ID: id, Page: sliderPage(id)}
	req.State, req.States = s.sliderStates(sl)
	return req
}

// sliderStates are the states a slider is drawn with: its entity's (nil
// while unknown), and of each other entity its settings name, what they
// read of it (site.Slider's Reads), for those known. A change to anything
// else of theirs leaves the drawing as it is.
func (s *Server) sliderStates(sl *site.Slider) (*slider.State, map[string]slider.State) {
	var own *slider.State
	if st, ok := s.src.State(sl.Entity); ok {
		own = &slider.State{State: st.State, Attributes: st.Attributes}
	}
	var others map[string]slider.State
	for _, id := range sl.States {
		st, ok := s.src.State(id)
		if !ok {
			continue
		}
		if others == nil {
			others = map[string]slider.State{}
		}
		rd := sl.Reads[id]
		if rd.All {
			others[id] = slider.State{State: st.State, Attributes: st.Attributes}
			continue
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
		others[id] = o
	}
	return own, others
}

// sliderPrint is a digest of the states a slider is drawn with
// (sliderStates): a change that leaves it as it was doesn't change the
// drawing.
func (s *Server) sliderPrint(sl *site.Slider) [32]byte {
	own, others := s.sliderStates(sl)
	b, _ := json.Marshal([]any{own, others})
	return sha256.Sum256(b)
}

// serveSlider answers a slider's request with its drawing and control, or a
// note when it can't be drawn.
func (s *Server) serveSlider(w http.ResponseWriter, r *http.Request, id string, sl *site.Slider) {
	res, err := s.keptSliderDraw(r.Context(), id, s.sliderRequest(r, id, sl))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err != nil {
		fmt.Fprint(w, `<span class="chart-empty">NO DATA</span>`)
		return
	}
	part := sliderPart{ID: id, HTML: template.HTML(res.HTML), Value: res.Value, Fraction: res.Fraction, Control: res.Control}
	if err := s.render.Fragment(w, "slider-drawn", part); err != nil {
		s.log.Error("render slider", "err", err)
	}
}

// drawSlider draws a slider, logging what LCARdS finds in its config.
func (s *Server) drawSlider(ctx context.Context, id string, req slider.Request) (*slider.Result, error) {
	res, err := s.sliders.Draw(ctx, req)
	if err != nil {
		s.log.Error("draw slider", "slider", id, "err", err)
		return nil, err
	}
	for _, e := range res.Errors {
		s.log.Warn("slider config", "slider", id, "lcards", e)
	}
	return res, nil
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
	_, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	sl, ok := ix.sliderByID[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	req := s.sliderRequest(r, id, sl)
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
	res, err := s.drawSlider(context.Background(), id, req) // a change the user made: drawn and set even if the browser goes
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
	if entity != sl.Entity || c.Domain != strings.SplitN(sl.Entity, ".", 2)[0] {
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
