package server

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/tpl"
)

// handleSSE streams per-element fragment updates to the browser over Server-
// Sent Events. Event names are element ids (an entity can appear on several
// pages with different presentations, so events are keyed by element, not
// entity). The htmx sse extension swaps each event into the element whose
// sse-swap matches. A page's stream (_/sse?page=<slug>) carries only that
// page's elements, cascades, charts and sliders; without a page it carries
// every page's, and the others match nothing. Controls and entity buttons
// are the site's, and go to every page.
// This is the primary live-update path; the page's infrequent hx-get poll is
// the fallback.
func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	rc := http.NewResponseController(w)
	// Long-lived stream: clear the server's WriteTimeout for this connection.
	_ = rc.SetWriteDeadline(time.Time{})

	// A site's page (/<site>/_/sse) wants its elements' updates and its
	// site's reloads; the Core and a console's status (/_/sse) want the
	// reloads of every site, including when their problems change. A
	// paired console's pages also go where the admin moves it.
	var siteName string
	var changes *ha.Changes
	var changed <-chan struct{} // nil: never ready
	page := r.URL.Query().Get("page")
	// theme is the theme the page was drawn with: when its theme follows
	// an entity and comes to be another, the page loads again in it.
	theme := r.URL.Query().Get("theme")
	// layout is the print of the layout templates' results the page was
	// drawn with (layout.go): when they change, it reloads too.
	layout := r.URL.Query().Get("layout")
	if r.PathValue("site") != "" {
		name, ix, ok := s.requestSite(w, r)
		if !ok {
			return
		}
		siteName = name
		// Only the changes of entities the site shows, its alerts follow,
		// or its sliders' drawings asked for (sliderReads) wake the
		// stream. The site is the one served now: a new build that leaves
		// the page as it is doesn't reload it, and the stream carries on.
		// The filter takes no lock, as it runs wherever a state is set.
		live := s.liveIndex(name)
		var cancel func()
		changes, cancel = s.src.Subscribe(func(id string) bool {
			cur := ix
			if live != nil {
				cur = live.Load()
			}
			return isAlertEntity(id) || cur.shows(id) || len(s.sliderReads.sliders(name, id)) > 0
		})
		defer cancel()
		changed = changes.C
	}
	st := stream{site: siteName, page: page}
	if d, ok := pairedDevice(r); ok {
		st.console = d.Hash
		s.heartbeat(d.Hash) // its LCARdS record's last_seen
	}
	events, unsubscribe := s.subscribe(st)
	defer unsubscribe()

	keepalive := time.NewTicker(25 * time.Second)
	defer keepalive.Stop()
	// A camera's picture shows a new frame every cameraEvery, as its
	// address changes (cameraStep). sentPics are the pictures' addresses
	// the stream sent last, by slot: an unchanged one isn't sent again.
	var cameraTick <-chan time.Time
	var cameraTimer *time.Timer
	if ix, ok := s.siteIndex(siteName); ok && siteName != "" && len(ix.cameras) > 0 {
		cameraTimer = time.NewTimer(untilCameraStep(time.Now()))
		defer cameraTimer.Stop()
		cameraTick = cameraTimer.C
	}
	sentPics := map[string]string{}
	// sentSliders are the states each slider was last redrawn for
	// (sliderPrint): a change to something it doesn't read, or that leaves
	// what it reads as it was, doesn't redraw it.
	sentSliders := map[string][32]byte{}
	// redrawn is when each pie, donut, gauge and slider was last told to
	// redraw; held are those a change came for within their refresh
	// (redrawGap), with the multiple of it on the clock they are told at,
	// once gapTimer rings.
	redrawn, held := map[string]time.Time{}, map[string]time.Time{}
	var gapAt time.Time // when gapTimer rings; zero: it is stopped
	gapTimer := time.NewTimer(time.Hour)
	gapTimer.Stop()
	defer gapTimer.Stop()
	ctx := r.Context()

	emit := func(event, frag string) bool {
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, frag)
		return rc.Flush() == nil
	}
	// tellRedraws tells the console to ask for each of ids again, at most once
	// its refresh (redrawGap): one changed again sooner is held, and told
	// when the refresh has passed, with the state it has then, at the next
	// whole multiple of the refresh on the clock: every console is told
	// together and asks for the same drawing, which the server draws once.
	// A slider is told only when what it is drawn with changed
	// (sliderPrint).
	tellRedraws := func(ix *index, ids []string) bool {
		now := time.Now().Round(0) // the clock's time, as the multiples are
		var next time.Duration
		for _, id := range ids {
			if gap := s.redrawGap(ix, id); gap > 0 {
				at, ok := held[id]
				if due := redrawn[id].Add(gap); !ok && now.Before(due) {
					at = due.Truncate(gap)
					if at.Before(due) {
						at = at.Add(gap)
					}
					held[id], ok = at, true
				}
				// A held one stays held until its multiple, even once its
				// refresh has passed, so it stays on the clock.
				if wait := at.Sub(now); ok && wait > 0 {
					if next == 0 || wait < next {
						next = wait
					}
					continue
				}
			}
			delete(held, id)
			if sl, ok := ix.sliderByID[id]; ok {
				p := s.sliderPrint(siteName, id, sl)
				if sent, ok := sentSliders[id]; ok && sent == p {
					continue
				}
				sentSliders[id] = p
			}
			redrawn[id] = now
			if !emit(id, "redraw") {
				return false
			}
		}
		// The timer rings for the soonest held one; when it does, the
		// later ones stay held for what remains of theirs.
		if at := now.Add(next); next > 0 && (gapAt.IsZero() || at.Before(gapAt)) {
			gapAt = at
			gapTimer.Reset(next)
		}
		return true
	}
	// slots are the stream's slots drawn with templates (streamSlots);
	// ran is ready after a template runs, when the held ones are asked
	// again, and holdTimer at holdLimit, when all are drawn regardless.
	slots := newStreamSlots(s.tpl.Pending, s.results)
	var ran <-chan struct{}
	holdTimer := time.NewTimer(time.Hour)
	holdTimer.Stop()
	defer holdTimer.Stop()
	// send draws a slot (slotKey) with draw, or holds it back; byResult:
	// for a change of one of its results.
	send := func(ix *index, key string, draw func(version uint64) bool, version uint64, byResult bool) bool {
		before := len(slots.held)
		ok := slots.send(ix.slotTpls[key], key, draw, version, byResult)
		if before == 0 && len(slots.held) > 0 {
			holdTimer.Reset(holdLimit)
		}
		return ok
	}
	// awaitRan draws the held slots that may be, and waits for the next
	// run for the rest. Ran comes first, so the run that ends one isn't
	// missed.
	awaitRan := func() bool {
		ran = nil
		if len(slots.held) == 0 {
			return true
		}
		ran = s.tpl.Ran()
		if !slots.release(false, s.src.Version()) {
			return false
		}
		if len(slots.held) == 0 {
			ran = nil
			holdTimer.Stop()
		}
		return true
	}
	// followTheme reloads the page when its theme or its layout has come
	// to be another, or, when the page reloaded too lately (nextPage),
	// looks again once it may; false when the stream ended.
	var themeTimer *time.Timer
	var themeWake <-chan time.Time
	defer func() {
		if themeTimer != nil {
			themeTimer.Stop()
		}
	}()
	followTheme := func() bool {
		next, nextLayout, wait := s.nextPage(ctx, siteName, page, theme, layout)
		if wait > 0 {
			if themeTimer == nil {
				themeTimer = time.NewTimer(wait)
				themeWake = themeTimer.C
			} else {
				themeTimer.Reset(wait)
			}
			return true
		}
		if next == theme && nextLayout == layout {
			return true
		}
		theme, layout = next, nextLayout // once: the page is on its way
		return emit(evReload, evReload)
	}

	fmt.Fprint(w, ": connected\n\n")
	_ = rc.Flush()
	// A page from another run of the server, before an update or a
	// restart, has the old run's CSS, scripts and element ids: it loads
	// again from this one. Its stream reconnects with the boot id it was
	// drawn with; a reconnect to this run carries this run's and stays.
	if r.URL.Query().Get("boot") != render.BootID() && !emit(evReload, evReload) {
		return
	}
	if !followTheme() {
		return
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-keepalive.C:
			fmt.Fprint(w, ": keepalive\n\n")
			if rc.Flush() != nil {
				return
			}
		case <-themeWake:
			if !followTheme() {
				return
			}
		case <-cameraTick:
			cameraTimer.Reset(untilCameraStep(time.Now()))
			ix, ok := s.siteIndex(siteName)
			if !ok {
				continue
			}
			for _, pid := range ix.cameras {
				if (page == "" || ix.pageOf[pid] == page) && !s.emitPicture(emit, ix, pid, sentPics) {
					return
				}
			}
		case ev := <-events:
			// reload: the site changed, and element ids may have moved, so
			// the page fetches itself again whole; goto: the console was
			// moved (frame.html's hooks).
			if !emit(ev, ev) {
				return
			}
		case <-changed:
			// Each entity changed since the last pass, once, at its latest state.
			ids := changes.Take()
			slots.pass()
			version := s.src.Version()
			// Sliders and pies, donuts and gauges redraw once a pass, however
			// many of their entities changed, after the rest.
			var redraws []string
			queued := map[string]bool{}
			redraw := func(id string) {
				if !queued[id] {
					queued[id] = true
					redraws = append(redraws, id)
				}
			}
			for _, id := range ids {
				if ev := s.alertEvent(r, siteName, id); ev != "" && !emit(ev, ev) {
					return
				}
				ix, ok := s.siteIndex(siteName)
				if !ok {
					continue
				}
				if (slices.Contains(ix.themeReads[id], page) || slices.Contains(ix.layoutReads[id], page)) && !followTheme() {
					return
				}
				// mine: the element is on this stream's page, or the stream is
				// for every page (no page, or one the site no longer has: its
				// reload is on the way).
				all := page == ""
				if !all {
					_, known := ix.pageBySlug[page]
					all = !known
				}
				mine := func(id string) bool { return all || ix.pageOf[id] == page }
				for _, le := range ix.elemsByEntity[id] {
					if !mine(le.ID) {
						continue
					}
					if !send(ix, slotKey("e", le.ID), func(version uint64) bool {
						frag, err := s.frags.get(ix, le.ID, version, func() (string, error) {
							ev := s.renderElem(le)
							return s.render.FragmentHTML(string(ev.Kind), ev.fragData())
						})
						return err != nil || emit(le.ID, frag)
					}, version, tpl.IsID(id)) {
						return
					}
				}
				// A cascade re-renders whole when any constituent entity changes.
				for _, cid := range ix.cascadesByEnt[id] {
					if !mine(cid) {
						continue
					}
					if !send(ix, slotKey("c", cid), func(version uint64) bool {
						frag, err := s.frags.get(ix, cid, version, func() (string, error) {
							return s.render.FragmentHTML("cascade-cols", s.renderCascade(cid, ix.cascadeByID[cid]))
						})
						return err != nil || emit(cid, frag)
					}, version, tpl.IsID(id)) {
						return
					}
				}
				// A weather section draws again whole with its entity, its
				// forecast or its alert.
				for _, wid := range ix.weathersByEnt[id] {
					if !mine(wid) {
						continue
					}
					frag, err := s.frags.get(ix, wid, version, func() (string, error) {
						return s.render.FragmentHTML("weather-body", s.renderWeather(wid, ix.weatherByID[wid]))
					})
					if err == nil && !emit(wid, frag) {
						return
					}
				}
				// A pie, donut or gauge redraws with any of its entities: each
				// console asks for it again at its own size (dash.html).
				for _, cid := range ix.chartsByEnt[id] {
					if mine(cid) {
						redraw(cid)
					}
				}
				// An entity's picture shows its new address (pictureSrc).
				for _, pid := range ix.picsByEnt[id] {
					if mine(pid) && !s.emitPicture(emit, ix, pid, sentPics) {
						return
					}
				}
				// A slider redraws with its entity, or one its settings name
				// or its drawings asked for (sliderReads), unless it is being
				// dragged (frame.html).
				for _, sid := range slices.Concat(ix.slidersByEnt[id], s.sliderReads.sliders(siteName, id)) {
					if mine(sid) {
						redraw(sid)
					}
				}
				// A page-level text or color drawn with a template's result
				// (slots.go): a site-wide one on every page's stream.
				for _, sid := range ix.slotsByEnt[id] {
					ps := ix.pageSlots[sid]
					if ps.Page != "" && !mine(sid) {
						continue
					}
					if !send(ix, slotKey("t", sid), func(version uint64) bool {
						frag, err := s.frags.get(ix, sid, version, func() (string, error) { return s.slotFrag(ps) })
						return err != nil || emit(sid, frag)
					}, version, tpl.IsID(id)) {
						return
					}
				}
				// Entity buttons show the state.
				for _, sid := range ix.stateSlots[id] {
					if !send(ix, slotKey("s", sid), func(version uint64) bool {
						frag, err := s.frags.get(ix, sid, version, func() (string, error) {
							return s.render.FragmentHTML("side-state", s.stateView(ix.stateButtons[sid]))
						})
						return err != nil || emit(sid, frag)
					}, version, tpl.IsID(id)) {
						return
					}
				}
				// Controls can change from outside (wall switch, HA app): refresh
				// the button. A control may render as a ctl-nav toggle, a section
				// pill-toggle or a sidebar side-toggle; emit each variant (an
				// absent one matches nothing).
				// Each of its looks has slots of its own (ix.looks).
				for _, c := range ix.controlsByEnt[id] {
					if !send(ix, slotKey("k", c.ID), func(version uint64) bool {
						for n, l := range ix.looks[c.ID] {
							suffix := fmt.Sprintf("%s-%d", c.ID, n)
							for _, v := range [][2]string{{"toggle", "ctl-"}, {"pill-toggle", "pill-"}, {"side-toggle", "side-"}} {
								frag, err := s.frags.get(ix, v[1]+suffix, version, func() (string, error) {
									return s.render.FragmentHTML(v[0], s.toggleView(c, l, n))
								})
								if err == nil && !emit(v[1]+suffix, frag) {
									return false
								}
							}
						}
						return true
					}, version, tpl.IsID(id)) {
						return
					}
				}
			}
			if ix, ok := s.siteIndex(siteName); ok && !tellRedraws(ix, redraws) {
				return
			}
			if !awaitRan() {
				return
			}
		case <-ran:
			if !awaitRan() {
				return
			}
		case <-holdTimer.C:
			if !slots.release(true, s.src.Version()) {
				return
			}
			ran = nil
		case <-gapTimer.C:
			gapAt = time.Time{}
			ids := slices.Sorted(maps.Keys(held))
			if ix, ok := s.siteIndex(siteName); ok && !tellRedraws(ix, ids) {
				return
			}
		}
	}
}

// holdLimit is the longest a stream holds a slot back for its templates.
const holdLimit = 2 * time.Second

// results are the results tids, as heldSlot keeps them.
func (s *Server) results(tids []string) []string {
	out := make([]string, len(tids))
	for i, id := range tids {
		st, _ := s.src.State(id)
		out[i] = st.State + "\x00" + tpl.Error(st)
	}
	return out
}

// sharedFrags keeps the fragments the streams send for a change, so that
// each is rendered once however many consoles show it: every stream that
// wakes for a change renders the same elements from the same states. Its
// fragments are for one version of the states (ha.Source.Version) and
// are dropped when the version moves; a site's reload brings a new index,
// so a new key.
type sharedFrags struct {
	mu      sync.Mutex
	version uint64
	m       map[fragKey]string
}

// fragKey is a fragment's site index and event (the slot it swaps into).
type fragKey struct {
	ix    *index
	event string
}

// get returns the fragment for event, rendering it unless a stream already
// has at this version. version is read before render runs, so a fragment
// kept for it shows its states or later ones; a stream that needs later
// ones has another change to take and asks again at a later version.
func (f *sharedFrags) get(ix *index, event string, version uint64, render func() (string, error)) (string, error) {
	k := fragKey{ix, event}
	f.mu.Lock()
	frag, ok := f.m[k]
	ok = ok && f.version == version
	f.mu.Unlock()
	if ok {
		return frag, nil
	}
	frag, err := render()
	if err != nil {
		return "", err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if version > f.version || f.m == nil {
		f.version, f.m = version, make(map[fragKey]string)
	}
	if version == f.version {
		f.m[k] = frag
	}
	return frag, nil
}
