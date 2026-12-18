package site

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// CheckEntities compares a loaded site with Home Assistant's current states
// (entity id → state) and returns warnings: entities HA doesn't have (with the
// closest id as a suggestion), number consoles bound to a state that isn't a
// number, and controls on entities that can't be switched. Warnings don't stop
// a site loading; they point at likely mistakes.
func CheckEntities(s *Site, states map[string]string) []Problem {
	var ps []Problem
	byDomain := map[string][]string{}
	for id := range states {
		d := domain(id)
		byDomain[d] = append(byDomain[d], id)
	}
	// A templated entity (its mirror) is checked as its template's
	// reads are: by whoever reads its result, in Home Assistant.
	missing := func(line int, what, id string) {
		if IsMirror(id) {
			return
		}
		msg := fmt.Sprintf("%s %s is not in Home Assistant", what, id)
		if near := nearest(id, byDomain[domain(id)]); len(near) > 0 {
			msg += fmt.Sprintf(" (did you mean %s?)", strings.Join(near, " or "))
		}
		ps = append(ps, Problem{line, msg})
	}

	seen := map[string]bool{} // one warning per item line
	for _, p := range s.Pages {
		for _, col := range p.Sections() {
			for _, sec := range col {
				if pc := sec.Picture; pc != nil && pc.Entity != "" && !seen[fmt.Sprint(pc.Line, pc.Entity)] {
					seen[fmt.Sprint(pc.Line, pc.Entity)] = true
					if _, ok := states[pc.Entity]; !ok {
						missing(pc.Line, "picture entity", pc.Entity)
					}
				}
				if w := sec.Weather; w != nil && !seen[fmt.Sprint(w.Line, w.Entity)] {
					seen[fmt.Sprint(w.Line, w.Entity)] = true
					if _, ok := states[w.Entity]; !ok {
						missing(w.Line, "weather entity", w.Entity)
					}
					if a := w.Alert; a != nil {
						if _, ok := states[a.Entity]; !ok {
							missing(w.Line, "weather alert entity", a.Entity)
						}
					}
				}
				if sl := sec.Slider; sl != nil && !seen[fmt.Sprint(sl.Line, sl.Entity)] {
					seen[fmt.Sprint(sl.Line, sl.Entity)] = true
					if _, ok := states[sl.Entity]; !ok {
						missing(sl.Line, "slider entity", sl.Entity)
					}
					for _, id := range sl.States {
						if _, ok := states[id]; !ok {
							missing(sl.Line, "slider: {states.…} entity", id)
						}
					}
				}
				if sec.Chart != nil {
					for _, b := range sec.Chart.Bands {
						if _, ok := states[b.Entity]; !ok && !seen[fmt.Sprint(b.Line, b.Entity)] {
							seen[fmt.Sprint(b.Line, b.Entity)] = true
							missing(b.Line, "state band entity", b.Entity)
						}
					}
				}
				for _, e := range sec.Elems {
					key := fmt.Sprint(e.Line, e.Entity)
					if seen[key] {
						continue
					}
					seen[key] = true
					st, ok := states[e.Entity]
					if IsMirror(e.Entity) {
						continue
					}
					if !ok {
						missing(e.Line, "entity", e.Entity)
						continue
					}
					if e.Kind == ElemBar || e.Kind == ElemMeter || e.Kind == ElemReadout && e.Readout.Colors != nil {
						if !isNumber(st) && !noValue(st) {
							msg := fmt.Sprintf("a %s item shows a number, but %s is %q", sec.Kind, e.Entity, st)
							if e.Kind == ElemReadout {
								msg = fmt.Sprintf("%s is %q, not a number: a readout's max and segments only color a number", e.Entity, st)
							}
							ps = append(ps, Problem{e.Line, msg})
						}
					}
				}
			}
		}
	}
	for _, bs := range s.Buttons() {
		for _, bt := range bs {
			if _, ok := states[bt.Entity]; bt.Entity != "" && !ok {
				missing(bt.Line, "button: entity", bt.Entity)
			}
		}
	}
	for _, c := range s.Controls {
		if _, ok := states[c.Entity]; !ok {
			missing(c.Line, "control "+c.ID+": entity", c.Entity)
			continue
		}
		if readOnly[domain(c.Entity)] && !IsMirror(c.Entity) {
			ps = append(ps, Problem{c.Line, fmt.Sprintf("control %s: %s can't be switched; show it as an item instead", c.ID, c.Entity)})
		}
	}
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Line < ps[j].Line })
	return ps
}

// readOnly domains have no on/off service: they belong in items, not controls.
var readOnly = map[string]bool{
	"sensor": true, "binary_sensor": true, "weather": true, "sun": true,
	"person": true, "device_tracker": true, "zone": true, "update": true,
	"event": true, "image": true, "camera": true,
}

// Format renders problems as "file:line: prefix message" lines.
func Format(file, prefix string, ps []Problem) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		loc := file
		if p.Line > 0 {
			loc = fmt.Sprintf("%s:%d", file, p.Line)
		}
		out[i] = fmt.Sprintf("%s: %s%s", loc, prefix, p.Msg)
	}
	return out
}

func domain(id string) string {
	if i := strings.IndexByte(id, '.'); i > 0 {
		return id[:i]
	}
	return ""
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return err == nil
}

func noValue(s string) bool {
	switch s {
	case "", "unknown", "unavailable":
		return true
	}
	return false
}

// nearest suggests ids for a missing one. Ids containing all of its words
// (bridge_lamp → bridge_desk_lamp) come first, up to three;
// otherwise the closest spelling, if it's plausibly a typo.
func nearest(id string, candidates []string) []string {
	words := strings.Split(id[strings.IndexByte(id, '.')+1:], "_")
	var supersets []string
	for _, c := range candidates {
		cw := toSet(strings.Split(c[strings.IndexByte(c, '.')+1:], "_"))
		all := true
		for _, w := range words {
			all = all && cw[w]
		}
		if all {
			supersets = append(supersets, c)
		}
	}
	if len(supersets) > 0 && len(supersets) <= 3 {
		sort.Strings(supersets)
		return supersets
	}
	if c := closest(id, candidates); c != "" {
		return []string{c}
	}
	return nil
}

// closest returns the candidate nearest id, if it's plausibly a typo of it.
func closest(id string, candidates []string) string {
	best, bestD := "", len(id)/4+2
	for _, c := range candidates {
		if d := editDistance(id, c); d < bestD || (d == bestD && best != "" && c < best) {
			best, bestD = c, d
		}
	}
	return best
}
