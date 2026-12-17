package ha

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestStoreSetGetHas(t *testing.T) {
	s := NewStore()
	if _, ok := s.Get("sensor.x"); ok {
		t.Fatal("empty store should not have sensor.x")
	}
	if s.Has("sensor.x") {
		t.Fatal("empty store Has should be false")
	}

	s.Set(State{EntityID: "sensor.x", State: "42"})
	st, ok := s.Get("sensor.x")
	if !ok || st.State != "42" {
		t.Fatalf("got %+v ok=%v, want state 42", st, ok)
	}
	if !s.Has("sensor.x") {
		t.Fatal("Has should be true after Set")
	}

	s.Set(State{EntityID: "sensor.x", State: "43"}) // overwrite
	if st, _ := s.Get("sensor.x"); st.State != "43" {
		t.Fatalf("overwrite failed: %s", st.State)
	}
}

// taken is what a subscriber would take now: nil when C isn't ready.
func taken(c *Changes) []string {
	select {
	case <-c.C:
		return c.Take()
	default:
		return nil
	}
}

func TestStoreSubscribeNotifiesOnChange(t *testing.T) {
	s := NewStore()
	c, cancel := s.Subscribe(nil)
	defer cancel()

	s.Set(State{EntityID: "sensor.x", State: "1"})
	if got := taken(c); !slices.Equal(got, []string{"sensor.x"}) {
		t.Fatalf("notified %v, want sensor.x", got)
	}

	// unchanged value → no notification
	s.Set(State{EntityID: "sensor.x", State: "1"})
	if got := taken(c); got != nil {
		t.Fatalf("unexpected notification for unchanged value: %v", got)
	}

	// changed value → notification
	s.Set(State{EntityID: "sensor.x", State: "2"})
	if taken(c) == nil {
		t.Fatal("expected a notification on changed value")
	}

	// changed attributes → notification (a light's brightness)
	s.Set(State{EntityID: "sensor.x", State: "2", Attributes: map[string]any{"brightness": 51.0}})
	if taken(c) == nil {
		t.Fatal("expected a notification on changed attributes")
	}
	s.Set(State{EntityID: "sensor.x", State: "2", Attributes: map[string]any{"brightness": 51.0}})
	if got := taken(c); got != nil {
		t.Fatalf("unexpected notification for unchanged attributes: %v", got)
	}

	// after cancel, no further notifications
	cancel()
	s.Set(State{EntityID: "sensor.x", State: "3"})
	if got := taken(c); got != nil {
		t.Fatalf("notified after cancel: %v", got)
	}
}

// A burst of changes, as when Home Assistant restarts, waits for the
// subscriber however long it is: every entity once, none lost.
func TestStoreSubscribeBurst(t *testing.T) {
	s := NewStore()
	c, cancel := s.Subscribe(nil)
	defer cancel()
	var want []string
	for i := range 5000 {
		id := fmt.Sprintf("sensor.e%04d", i)
		want = append(want, id)
		for v := range 3 { // each changes a few times
			s.Set(State{EntityID: id, State: fmt.Sprint(v)})
		}
	}
	if got := taken(c); !slices.Equal(got, want) {
		t.Fatalf("took %d changes, want each of the %d entities once", len(got), len(want))
	}
	if got := taken(c); got != nil {
		t.Errorf("changes left after taking them: %d", len(got))
	}
}

// A subscriber hears only of the entities it wants.
func TestStoreSubscribeWant(t *testing.T) {
	s := NewStore()
	c, cancel := s.Subscribe(func(id string) bool { return strings.HasPrefix(id, "light.") })
	defer cancel()
	s.Set(State{EntityID: "sensor.x", State: "1"})
	if got := taken(c); got != nil {
		t.Fatalf("woken by an entity it doesn't want: %v", got)
	}
	s.Set(State{EntityID: "light.bridge", State: "on"})
	s.Set(State{EntityID: "sensor.y", State: "1"})
	if got := taken(c); !slices.Equal(got, []string{"light.bridge"}) {
		t.Errorf("took %v, want light.bridge", got)
	}
}

func TestStoreAllSorted(t *testing.T) {
	s := NewStore()
	s.Set(State{EntityID: "sensor.b"})
	s.Set(State{EntityID: "sensor.a"})
	s.Set(State{EntityID: "sensor.c"})

	all := s.All()
	if len(all) != 3 {
		t.Fatalf("want 3, got %d", len(all))
	}
	if all[0].EntityID != "sensor.a" || all[1].EntityID != "sensor.b" || all[2].EntityID != "sensor.c" {
		t.Fatalf("not sorted by entity_id: %v", all)
	}
}

// The version moves with each change, and not when a state is set again
// unchanged.
func TestStoreVersion(t *testing.T) {
	s := NewStore()
	v := s.Version()
	s.Set(State{EntityID: "light.bridge", State: "on"})
	if s.Version() != v+1 {
		t.Fatalf("a new entity: version %d, want %d", s.Version(), v+1)
	}
	s.Set(State{EntityID: "light.bridge", State: "on"})
	if s.Version() != v+1 {
		t.Errorf("set again unchanged: version %d, want %d", s.Version(), v+1)
	}
	s.Set(State{EntityID: "light.bridge", State: "on", Attributes: map[string]any{"brightness": 51.0}})
	s.Set(State{EntityID: "light.bridge", State: "off"})
	if s.Version() != v+3 {
		t.Errorf("an attribute, then the state: version %d, want %d", s.Version(), v+3)
	}
}

// Remove drops an entity and tells its subscribers, once; one that isn't
// there tells no one.
func TestStoreRemove(t *testing.T) {
	s := NewStore()
	s.grace = 0
	s.Set(State{EntityID: "sensor.demo_temperature", State: "20"})
	changes, cancel := s.Subscribe(nil)
	defer cancel()
	v := s.Version()

	s.Remove("sensor.demo_temperature")
	if s.Has("sensor.demo_temperature") {
		t.Error("still there after Remove")
	}
	if got := changes.Take(); len(got) != 1 || got[0] != "sensor.demo_temperature" {
		t.Errorf("subscribers heard %v, want the removed entity", got)
	}
	if s.Version() == v {
		t.Error("the version didn't move")
	}

	v = s.Version()
	s.Remove("sensor.demo_temperature")
	if got := changes.Take(); len(got) != 0 || s.Version() != v {
		t.Errorf("removing what isn't there: heard %v, version moved %v", got, s.Version() != v)
	}
}

// An entity Remove drops keeps its last state, and tells no one, until the
// grace is over.
func TestStoreRemoveGrace(t *testing.T) {
	s := NewStore()
	s.grace = 20 * time.Millisecond
	s.Set(State{EntityID: "sensor.demo_temperature", State: "20"})
	changes, cancel := s.Subscribe(nil)
	defer cancel()
	v := s.Version()

	s.Remove("sensor.demo_temperature")
	s.Remove("sensor.demo_temperature") // again while waiting: one removal
	if st, ok := s.Get("sensor.demo_temperature"); !ok || st.State != "20" {
		t.Errorf("during the grace: %+v, %v; want the last state", st, ok)
	}
	if got := changes.Take(); len(got) != 0 || s.Version() != v {
		t.Errorf("during the grace: heard %v, version moved %v", got, s.Version() != v)
	}

	select {
	case <-changes.C:
	case <-time.After(2 * time.Second):
		t.Fatal("no change after the grace")
	}
	if s.Has("sensor.demo_temperature") {
		t.Error("still there after the grace")
	}
	if got := changes.Take(); len(got) != 1 || got[0] != "sensor.demo_temperature" {
		t.Errorf("subscribers heard %v, want the removed entity", got)
	}
	if s.Version() == v {
		t.Error("the version didn't move")
	}
}

// An entity back within the grace (an integration reloaded) keeps its
// place: with the same state no one hears of it, with another it is a
// change.
func TestStoreRemoveKept(t *testing.T) {
	s := NewStore()
	s.grace = 20 * time.Millisecond
	s.Set(State{EntityID: "sensor.demo_temperature", State: "20"})
	s.Set(State{EntityID: "light.bridge", State: "on"})
	s.Set(State{EntityID: "switch.demo_outlet", State: "off"})
	changes, cancel := s.Subscribe(nil)
	defer cancel()

	s.Remove("sensor.demo_temperature")
	s.Remove("light.bridge")
	s.Remove("switch.demo_outlet")
	s.Set(State{EntityID: "sensor.demo_temperature", State: "20"})
	s.Set(State{EntityID: "light.bridge", State: "off"})
	s.Delete("switch.demo_outlet")
	if got := changes.Take(); len(got) != 1 || got[0] != "light.bridge" {
		t.Errorf("heard %v, want only the light that changed", got)
	}

	time.Sleep(5 * s.grace)
	if got := changes.Take(); len(got) != 0 {
		t.Errorf("after the grace: heard %v, want nothing", got)
	}
	if !s.Has("sensor.demo_temperature") || !s.Has("light.bridge") {
		t.Error("an entity that came back was dropped")
	}
	if s.Has("switch.demo_outlet") {
		t.Error("a deleted entity came back")
	}
}

// Add inserts a state only when the store has none for its entity, and
// tells subscribers of the one it inserts.
func TestStoreAdd(t *testing.T) {
	s := NewStore()
	c, cancel := s.Subscribe(func(string) bool { return true })
	defer cancel()
	if got := s.Add(State{EntityID: "input_text.room", State: "5.8"}); got.State != "5.8" {
		t.Fatalf("added %+v", got)
	}
	if ids := c.Take(); !slices.Equal(ids, []string{"input_text.room"}) {
		t.Errorf("told %v", ids)
	}
	s.Set(State{EntityID: "input_text.room", State: "bridge"})
	c.Take()
	if got := s.Add(State{EntityID: "input_text.room", State: "7.1"}); got.State != "bridge" {
		t.Errorf("Add replaced the state: %+v", got)
	}
	if st, _ := s.Get("input_text.room"); st.State != "bridge" {
		t.Errorf("state %q", st.State)
	}
	if ids := c.Take(); len(ids) != 0 {
		t.Errorf("an Add that inserted nothing told %v", ids)
	}
}

// A state the mock makes up for an entity read the first time never
// replaces one set meanwhile.
func TestMockSeedKeepsSetState(t *testing.T) {
	for i := range 1000 {
		m := NewMock()
		id := fmt.Sprintf("input_text.room_%d", i)
		done := make(chan struct{})
		go func() {
			defer close(done)
			m.State(id)
		}()
		m.CallService("input_text", "set_value", map[string]any{"value": "bridge"}, map[string]any{"entity_id": id})
		<-done
		if st, _ := m.State(id); st.State != "bridge" {
			t.Fatalf("run %d: %s is %q, not the value set", i, id, st.State)
		}
	}
}
