package server

import "slices"

// streamSlots are a stream's slots drawn with templates (#85): it holds
// one back while one of its templates has a run coming for a change
// (tpl.Resolver.Pending), so a state's change and the results it makes
// are sent together, and sends each at most once a pass.
type streamSlots struct {
	pending func(tids []string) bool
	results func(tids []string) []string // the results tids, to compare
	// held are the slots held back, by slotKey.
	held map[string]heldSlot
	// drawnWith are the results each slot was last sent with: a result
	// the stream has drawn already (a template that ran before the stream
	// saw its state's change) doesn't send it again.
	drawnWith map[string][]string
	// drawn are the slots this pass has sent: each once, however many of
	// its states and results changed.
	drawn map[string]bool
}

// heldSlot is a slot held back: its results' ids, the results as they
// were when it was held, and how to draw it.
type heldSlot struct {
	tids    []string
	results []string
	draw    func(version uint64) bool
}

func newStreamSlots(pending func([]string) bool, results func([]string) []string) *streamSlots {
	return &streamSlots{pending: pending, results: results,
		held: map[string]heldSlot{}, drawnWith: map[string][]string{}, drawn: map[string]bool{}}
}

// pass starts a pass over changes.
func (ss *streamSlots) pass() { clear(ss.drawn) }

// send draws the slot key, drawn with the results tids, or holds it
// back; byResult: for a change of one of its results. False when the
// stream ended.
func (ss *streamSlots) send(tids []string, key string, draw func(version uint64) bool, version uint64, byResult bool) bool {
	if ss.drawn[key] {
		return true
	}
	if len(tids) > 0 {
		if ss.pending(tids) {
			ss.held[key] = heldSlot{tids: tids, results: ss.results(tids), draw: draw}
			return true
		}
		now := ss.results(tids)
		if byResult && slices.Equal(ss.drawnWith[key], now) {
			delete(ss.held, key)
			return true
		}
		ss.drawnWith[key] = now
	}
	delete(ss.held, key)
	ss.drawn[key] = true
	return draw(version)
}

// release draws the slots held whose templates are pending no more, or
// all of them (always), and forgets them: one whose results changed
// while it was held is drawn by that change, unless always. False when
// the stream ended.
func (ss *streamSlots) release(always bool, version uint64) bool {
	for key, h := range ss.held {
		if !always && ss.pending(h.tids) {
			continue
		}
		delete(ss.held, key)
		now := ss.results(h.tids)
		if always || slices.Equal(h.results, now) {
			ss.drawnWith[key] = now
			if !h.draw(version) {
				return false
			}
		}
	}
	return true
}
