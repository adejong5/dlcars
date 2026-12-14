package server

import (
	"slices"
	"testing"
)

// fakeResults are templates' results and whether each has a run coming.
type fakeResults struct {
	result  map[string]string
	pending map[string]bool
}

func (f *fakeResults) slots() *streamSlots {
	return newStreamSlots(func(tids []string) bool {
		return slices.ContainsFunc(tids, func(id string) bool { return f.pending[id] })
	}, func(tids []string) []string {
		out := make([]string, len(tids))
		for i, id := range tids {
			out[i] = f.result[id]
		}
		return out
	})
}

// drawLog counts the draws of each slot, and what result each saw.
type drawLog struct {
	f    *fakeResults
	seen []string
}

func (d *drawLog) draw(tid string) func(uint64) bool {
	return func(uint64) bool {
		d.seen = append(d.seen, d.f.result[tid])
		return true
	}
}

// A pass whose result change comes before its state's (an entity that
// sorts after tpl.…) sends the slot once.
func TestSlotOncePerPass(t *testing.T) {
	f := &fakeResults{result: map[string]string{"tpl.a": "1 W"}}
	ss, d := f.slots(), &drawLog{f: f}
	tids := []string{"tpl.a"}
	ss.pass()
	ss.send(tids, "e:a-0", d.draw("tpl.a"), 1, false)
	// The template ran before the stream woke: its result and its state
	// in one pass, the result first.
	f.result["tpl.a"] = "2 W"
	ss.pass()
	ss.send(tids, "e:a-0", d.draw("tpl.a"), 2, true)
	ss.send(tids, "e:a-0", d.draw("tpl.a"), 2, false)
	if !slices.Equal(d.seen, []string{"1 W", "2 W"}) {
		t.Errorf("drawn with %v, want 1 W then 2 W once", d.seen)
	}
	// The state first, then its result in the next pass: drawn already.
	f.result["tpl.a"] = "3 W"
	ss.pass()
	ss.send(tids, "e:a-0", d.draw("tpl.a"), 3, false)
	ss.pass()
	ss.send(tids, "e:a-0", d.draw("tpl.a"), 3, true)
	if !slices.Equal(d.seen, []string{"1 W", "2 W", "3 W"}) {
		t.Errorf("drawn with %v, want 3 W once", d.seen)
	}
}

// A held slot is drawn once its own templates have run, not another's;
// one whose result changed meanwhile is left to that change.
func TestSlotRelease(t *testing.T) {
	f := &fakeResults{result: map[string]string{"tpl.a": "low", "tpl.b": "x"}, pending: map[string]bool{"tpl.a": true, "tpl.b": true}}
	ss, d := f.slots(), &drawLog{f: f}
	ss.pass()
	ss.send([]string{"tpl.a"}, "e:a", d.draw("tpl.a"), 1, false)
	ss.send([]string{"tpl.b"}, "e:b", d.draw("tpl.b"), 1, false)
	if len(d.seen) != 0 || len(ss.held) != 2 {
		t.Fatalf("drawn %v, held %d: want both held", d.seen, len(ss.held))
	}
	// a ran, its result as it was: drawn, though b is still pending.
	f.pending["tpl.a"] = false
	ss.release(false, 2)
	if !slices.Equal(d.seen, []string{"low"}) || len(ss.held) != 1 {
		t.Fatalf("drawn %v, held %d: want a drawn and b held", d.seen, len(ss.held))
	}
	// b ran and its result changed: its change draws it.
	f.pending["tpl.b"], f.result["tpl.b"] = false, "y"
	ss.release(false, 3)
	if len(d.seen) != 1 || len(ss.held) != 0 {
		t.Fatalf("drawn %v, held %d: want b left to its change", d.seen, len(ss.held))
	}
	ss.pass()
	ss.send([]string{"tpl.b"}, "e:b", d.draw("tpl.b"), 3, true)
	if !slices.Equal(d.seen, []string{"low", "y"}) {
		t.Errorf("drawn %v, want b with its new result", d.seen)
	}
	// Past the limit, all are drawn, pending or not.
	f.pending["tpl.a"] = true
	ss.pass()
	ss.send([]string{"tpl.a"}, "e:a", d.draw("tpl.a"), 4, false)
	ss.release(true, 4)
	if len(d.seen) != 3 || len(ss.held) != 0 {
		t.Errorf("drawn %v, held %d: want all drawn", d.seen, len(ss.held))
	}
}
