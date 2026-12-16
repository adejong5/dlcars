package ha

import (
	"fmt"
	"slices"
	"strings"
	"testing"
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
