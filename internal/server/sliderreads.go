package server

import (
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/adejong5/dlcars/internal/site"
)

// sliderReadsMax is how many entities a slider's drawings may add to what it
// reads, and how many attributes of each by name, past which all of it is
// read: a template that builds ids or attribute names without end (from the
// time, say) can't make the server follow ever more of them.
const sliderReadsMax = 32

// sliderReads are the entities each slider's drawings asked for that its
// settings don't name, such as one a template builds the id of
// (states['sensor.' + room]), and what the drawings read of each: learned
// as sliders are drawn (slider.Result's Missing and Reads), drawn with from
// then on, and followed for redraws, until a drawing no longer asks for
// one (keep) or the site reloads (forget).
// Readers take no lock: a stream's filter runs wherever a state is set
// (ha.Source's Subscribe), so the sets are a snapshot, replaced whole when a
// slider learns something.
type sliderReads struct {
	mu   sync.Mutex // writers
	snap atomic.Pointer[sliderReadsSnap]
}

// sliderReadsSnap is the learned entities by site, both ways round, and
// what each slider's drawings read of them (none yet: all of it).
type sliderReadsSnap struct {
	bySlider map[string]map[string][]string                   // site → slider → its entities, sorted
	byEntity map[string]map[string][]string                   // site → entity → the sliders that read it
	reads    map[string]map[string]map[string]site.SliderRead // site → slider → entity → what is read of it
}

// of is the entities a site's slider learned.
func (r *sliderReads) of(siteName, slider string) []string {
	if sn := r.snap.Load(); sn != nil {
		return sn.bySlider[siteName][slider]
	}
	return nil
}

// sliders is the site's sliders that learned entity.
func (r *sliderReads) sliders(siteName, entity string) []string {
	if sn := r.snap.Load(); sn != nil {
		return sn.byEntity[siteName][entity]
	}
	return nil
}

// read is what a site's slider's drawings read of an entity it learned; ok
// is false until a drawing was given the entity, and all of it is read.
func (r *sliderReads) read(siteName, slider, entity string) (site.SliderRead, bool) {
	if sn := r.snap.Load(); sn != nil {
		rd, ok := sn.reads[siteName][slider][entity]
		return rd, ok
	}
	return site.SliderRead{}, false
}

// learn adds entities to what a site's slider reads, up to sliderReadsMax,
// and what a drawing read of those it learned to what is read of them. It
// returns the entities it didn't read before, and whether a drawing read
// some part of one that wasn't passed to it (what was read of it was known,
// and this is more).
func (r *sliderReads) learn(siteName, slider string, ids []string, reads map[string]site.SliderRead) (fresh []string, grown bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.snap.Load()
	var had []string
	var hadReads map[string]site.SliderRead
	if old != nil {
		had = old.bySlider[siteName][slider]
		hadReads = old.reads[siteName][slider]
	}
	for _, id := range ids {
		if !slices.Contains(had, id) && !slices.Contains(fresh, id) && len(had)+len(fresh) < sliderReadsMax {
			fresh = append(fresh, id)
		}
	}
	nextReads, readsChanged := hadReads, false
	for e, rd := range reads {
		if !slices.Contains(had, e) && !slices.Contains(fresh, e) {
			continue // not one it learned: its settings name it, or it is its own
		}
		was, known := hadReads[e]
		merged := mergeRead(was, rd)
		if known && sameRead(merged, was) {
			continue
		}
		if known && !was.All {
			grown = true // drawn with was alone, and read more
		}
		if !readsChanged { // the old snapshot's: copied before it changes
			nextReads, readsChanged = maps.Clone(hadReads), true
			if nextReads == nil {
				nextReads = map[string]site.SliderRead{}
			}
		}
		nextReads[e] = merged
	}
	if len(fresh) == 0 && !readsChanged {
		return nil, false
	}
	next := old.clone()
	// the site's maps are the old snapshot's: copied before they change
	next.bySlider[siteName] = maps.Clone(next.bySlider[siteName])
	next.byEntity[siteName] = maps.Clone(next.byEntity[siteName])
	next.reads[siteName] = maps.Clone(next.reads[siteName])
	if next.bySlider[siteName] == nil {
		next.bySlider[siteName] = map[string][]string{}
		next.byEntity[siteName] = map[string][]string{}
	}
	if next.reads[siteName] == nil {
		next.reads[siteName] = map[string]map[string]site.SliderRead{}
	}
	if len(fresh) > 0 {
		mine := slices.Concat(had, fresh)
		slices.Sort(mine)
		next.bySlider[siteName][slider] = mine
		for _, id := range fresh {
			next.byEntity[siteName][id] = append(slices.Clone(next.byEntity[siteName][id]), slider)
		}
	}
	if readsChanged {
		next.reads[siteName][slider] = nextReads
	}
	r.snap.Store(next)
	return fresh, grown
}

// mergeRead is what is read of an entity in either a or b: all of it past
// sliderReadsMax attributes.
func mergeRead(a, b site.SliderRead) site.SliderRead {
	if a.All || b.All {
		return site.SliderRead{All: true}
	}
	attrs := slices.Concat(a.Attributes, b.Attributes)
	slices.Sort(attrs)
	attrs = slices.Compact(attrs)
	if len(attrs) > sliderReadsMax {
		return site.SliderRead{All: true}
	}
	return site.SliderRead{State: a.State || b.State, Attributes: attrs}
}

func sameRead(a, b site.SliderRead) bool {
	return a.All == b.All && a.State == b.State && slices.Equal(a.Attributes, b.Attributes)
}

// keep drops the entities a site's slider learned that a drawing didn't ask
// for (asked: those it was missing, and those it looked up), and what is
// read of them, and reports whether it dropped any: a template that builds
// another id now (from another entity's state, say) stops following the
// old one, and frees its place.
func (r *sliderReads) keep(siteName, slider string, asked []string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.snap.Load()
	if old == nil {
		return false
	}
	had := old.bySlider[siteName][slider]
	var gone []string
	for _, e := range had {
		if !slices.Contains(asked, e) {
			gone = append(gone, e)
		}
	}
	if len(gone) == 0 {
		return false
	}
	next := old.clone()
	next.bySlider[siteName] = maps.Clone(next.bySlider[siteName])
	next.byEntity[siteName] = maps.Clone(next.byEntity[siteName])
	next.reads[siteName] = maps.Clone(next.reads[siteName])
	mine := slices.DeleteFunc(slices.Clone(had), func(e string) bool { return slices.Contains(gone, e) })
	if len(mine) == 0 {
		delete(next.bySlider[siteName], slider)
	} else {
		next.bySlider[siteName][slider] = mine
	}
	for _, e := range gone {
		others := slices.DeleteFunc(slices.Clone(next.byEntity[siteName][e]), func(s string) bool { return s == slider })
		if len(others) == 0 {
			delete(next.byEntity[siteName], e)
		} else {
			next.byEntity[siteName][e] = others
		}
	}
	if rd := next.reads[siteName][slider]; rd != nil {
		rd = maps.Clone(rd)
		for _, e := range gone {
			delete(rd, e)
		}
		next.reads[siteName][slider] = rd
	}
	r.snap.Store(next)
	return true
}

// forget drops what a site's sliders learned, on its reload, those gone
// says (nil: all): they may have changed, and learn again as they are
// drawn.
func (r *sliderReads) forget(siteName string, gone func(slider string) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.snap.Load()
	if old == nil || old.bySlider[siteName] == nil && old.reads[siteName] == nil {
		return
	}
	next := old.clone()
	if gone == nil {
		delete(next.bySlider, siteName)
		delete(next.byEntity, siteName)
		delete(next.reads, siteName)
		r.snap.Store(next)
		return
	}
	bySlider := maps.Clone(next.bySlider[siteName])
	reads := maps.Clone(next.reads[siteName])
	byEntity := map[string][]string{}
	for slider, ids := range next.bySlider[siteName] {
		if gone(slider) {
			delete(bySlider, slider)
			delete(reads, slider)
			continue
		}
		for _, id := range ids {
			byEntity[id] = append(byEntity[id], slider)
		}
	}
	for slider := range next.reads[siteName] {
		if gone(slider) {
			delete(reads, slider)
		}
	}
	for _, sliders := range byEntity {
		slices.Sort(sliders)
	}
	next.bySlider[siteName], next.byEntity[siteName], next.reads[siteName] = bySlider, byEntity, reads
	r.snap.Store(next)
}

// clone copies the snapshot's maps of sites (nil gives an empty one). Each
// site's maps are still the old snapshot's: copy one before changing it.
func (sn *sliderReadsSnap) clone() *sliderReadsSnap {
	next := &sliderReadsSnap{bySlider: map[string]map[string][]string{}, byEntity: map[string]map[string][]string{},
		reads: map[string]map[string]map[string]site.SliderRead{}}
	if sn == nil {
		return next
	}
	maps.Copy(next.bySlider, sn.bySlider)
	maps.Copy(next.byEntity, sn.byEntity)
	maps.Copy(next.reads, sn.reads)
	return next
}
