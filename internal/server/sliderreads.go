package server

import (
	"maps"
	"slices"
	"sync"
	"sync/atomic"
)

// sliderReadsMax is how many entities a slider's drawings may add to what it
// reads: a template that builds ids without end (from the time, say) can't
// make the server follow ever more of them.
const sliderReadsMax = 32

// sliderReads are the entities each slider's drawings asked for that its
// settings don't name, such as one a template builds the id of
// (states['sensor.' + room]): learned as sliders are drawn (slider.Result's
// Missing), drawn with from then on, and followed for redraws. They are kept
// until the site reloads. Readers take no lock: a stream's filter runs
// wherever a state is set (ha.Source's Subscribe), so the sets are a
// snapshot, replaced whole when a slider learns one.
type sliderReads struct {
	mu   sync.Mutex // writers
	snap atomic.Pointer[sliderReadsSnap]
}

// sliderReadsSnap is the learned entities by site, both ways round.
type sliderReadsSnap struct {
	bySlider map[string]map[string][]string // site → slider → its entities, sorted
	byEntity map[string]map[string][]string // site → entity → the sliders that read it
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

// learn adds entities to what a site's slider reads, up to sliderReadsMax,
// and returns those it didn't read before.
func (r *sliderReads) learn(siteName, slider string, ids []string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.snap.Load()
	had := []string(nil)
	if old != nil {
		had = old.bySlider[siteName][slider]
	}
	var fresh []string
	for _, id := range ids {
		if !slices.Contains(had, id) && !slices.Contains(fresh, id) && len(had)+len(fresh) < sliderReadsMax {
			fresh = append(fresh, id)
		}
	}
	if len(fresh) == 0 {
		return nil
	}
	next := old.clone()
	mine := slices.Concat(had, fresh)
	slices.Sort(mine)
	// the site's maps are the old snapshot's: copied before they change
	next.bySlider[siteName] = maps.Clone(next.bySlider[siteName])
	next.byEntity[siteName] = maps.Clone(next.byEntity[siteName])
	if next.bySlider[siteName] == nil {
		next.bySlider[siteName] = map[string][]string{}
		next.byEntity[siteName] = map[string][]string{}
	}
	next.bySlider[siteName][slider] = mine
	for _, id := range fresh {
		next.byEntity[siteName][id] = append(slices.Clone(next.byEntity[siteName][id]), slider)
	}
	r.snap.Store(next)
	return fresh
}

// forget drops what a site's sliders learned, on its reload: its sliders
// may have changed, and learn again as they are drawn.
func (r *sliderReads) forget(siteName string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	old := r.snap.Load()
	if old == nil || old.bySlider[siteName] == nil {
		return
	}
	next := old.clone()
	delete(next.bySlider, siteName)
	delete(next.byEntity, siteName)
	r.snap.Store(next)
}

// clone copies the snapshot's maps of sites (nil gives an empty one). Each
// site's maps are still the old snapshot's: copy one before changing it.
func (sn *sliderReadsSnap) clone() *sliderReadsSnap {
	next := &sliderReadsSnap{bySlider: map[string]map[string][]string{}, byEntity: map[string]map[string][]string{}}
	if sn == nil {
		return next
	}
	for site, m := range sn.bySlider {
		next.bySlider[site] = m
	}
	for site, m := range sn.byEntity {
		next.byEntity[site] = m
	}
	return next
}
