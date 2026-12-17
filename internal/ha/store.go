package ha

import (
	"reflect"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// RemoveGrace is how long Remove waits before it drops an entity. Home
// Assistant removes and adds back every entity of an integration it
// reloads: an entity back within the grace keeps its place, and if its
// state is the same, nothing is drawn again.
const RemoveGrace = 30 * time.Second

// Store is a concurrent-safe in-memory cache of entity states, keyed by
// entity_id. It is the shared sink that the mock provider and the live HA
// client write into, and that the HTTP handlers read from. It also broadcasts
// entity changes to subscribers (the SSE endpoint).
type Store struct {
	mu      sync.RWMutex
	m       map[string]State
	subs    map[int]*Changes // subscriber id → its changes
	nextSub int
	version atomic.Uint64 // the changes so far

	grace time.Duration          // RemoveGrace; 0 drops at once
	gone  map[string]*time.Timer // entities Remove drops when their timer fires
}

// NewStore returns an empty store.
func NewStore() *Store {
	return &Store{m: make(map[string]State), grace: RemoveGrace}
}

// Get returns the state for an entity and whether it is present.
func (s *Store) Get(id string) (State, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st, ok := s.m[id]
	return st, ok
}

// Has reports whether an entity is present.
func (s *Store) Has(id string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.m[id]
	return ok
}

// Set inserts or replaces a state (keyed by its EntityID) and, if its value
// or attributes changed, notifies subscribers with the entity_id: a slider
// shows an attribute, a light's brightness say.
func (s *Store) Set(st State) {
	s.mu.Lock()
	s.keep(st.EntityID)
	old, existed := s.m[st.EntityID]
	s.m[st.EntityID] = st
	changed := !existed || old.State != st.State || !reflect.DeepEqual(old.Attributes, st.Attributes)
	if changed {
		s.version.Add(1)
	}
	var targets []*Changes
	if changed && len(s.subs) > 0 {
		targets = make([]*Changes, 0, len(s.subs))
		for _, c := range s.subs {
			targets = append(targets, c)
		}
	}
	s.mu.Unlock()

	// want runs outside the store's lock, so it may read states.
	for _, c := range targets {
		c.add(st.EntityID)
	}
}

// Add inserts st unless the store already has its entity, and returns
// the state the store has then: st, or the one already there. Unlike a
// Get then a Set, two callers can't both find the entity missing, so a
// state made up for one that is missing never replaces one set meanwhile.
func (s *Store) Add(st State) State {
	s.mu.Lock()
	if old, ok := s.m[st.EntityID]; ok {
		s.mu.Unlock()
		return old
	}
	s.keep(st.EntityID)
	s.m[st.EntityID] = st
	s.version.Add(1)
	targets := make([]*Changes, 0, len(s.subs))
	for _, c := range s.subs {
		targets = append(targets, c)
	}
	s.mu.Unlock()

	for _, c := range targets {
		c.add(st.EntityID)
	}
	return st
}

// Delete drops a state, if there is one, and tells no one: a state no
// one shows any more.
func (s *Store) Delete(id string) {
	s.mu.Lock()
	s.keep(id)
	delete(s.m, id)
	s.mu.Unlock()
}

// keep cancels a Remove still waiting for id. s.mu is held.
func (s *Store) keep(id string) {
	if t, ok := s.gone[id]; ok {
		t.Stop()
		delete(s.gone, id)
	}
}

// Remove drops an entity Home Assistant no longer has, after RemoveGrace,
// and then notifies subscribers with its entity_id, as a change does: what
// shows it is drawn again without it. Until then the entity keeps its last
// state, and a Set or Delete cancels the removal. An entity that isn't
// there, or is already being removed, is left as it is.
func (s *Store) Remove(id string) {
	s.mu.Lock()
	_, ok := s.m[id]
	_, waiting := s.gone[id]
	if !ok || waiting {
		s.mu.Unlock()
		return
	}
	if s.grace <= 0 {
		targets := s.drop(id)
		s.mu.Unlock()
		notify(targets, id)
		return
	}
	if s.gone == nil {
		s.gone = make(map[string]*time.Timer)
	}
	var t *time.Timer
	t = time.AfterFunc(s.grace, func() {
		s.mu.Lock()
		if s.gone[id] != t { // kept since
			s.mu.Unlock()
			return
		}
		delete(s.gone, id)
		targets := s.drop(id)
		s.mu.Unlock()
		notify(targets, id)
	})
	s.gone[id] = t
	s.mu.Unlock()
}

// drop deletes id, moves the version and returns the subscribers to
// notify. s.mu is held; notify runs after it is released, since want may
// read states.
func (s *Store) drop(id string) []*Changes {
	delete(s.m, id)
	s.version.Add(1)
	targets := make([]*Changes, 0, len(s.subs))
	for _, c := range s.subs {
		targets = append(targets, c)
	}
	return targets
}

func notify(targets []*Changes, id string) {
	for _, c := range targets {
		c.add(id)
	}
}

// Version counts the changes Set and Remove have made: it moves whenever a
// state's value or attributes change (a new entity or a removed one
// included, once its grace is over), and only then.
func (s *Store) Version() uint64 { return s.version.Load() }

// All returns every state as a snapshot, sorted by entity_id for stable output.
func (s *Store) All() []State {
	s.mu.RLock()
	out := make([]State, 0, len(s.m))
	for _, st := range s.m {
		out = append(out, st)
	}
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].EntityID < out[j].EntityID })
	return out
}

// Changes is a subscriber's changed entities: C is ready when there are
// any, and Take returns them. A change waits in the set until it is taken,
// and an entity that changes again before then is in it once, so a burst
// (Home Assistant restarting, say) costs the subscriber one pass over the
// latest states and loses nothing.
type Changes struct {
	C <-chan struct{}

	want    func(id string) bool // nil: every entity
	wake    chan struct{}        // C, with one slot
	mu      sync.Mutex
	pending map[string]struct{}
}

func (c *Changes) add(id string) {
	if c.want != nil && !c.want(id) {
		return
	}
	c.mu.Lock()
	c.pending[id] = struct{}{}
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default: // already woken
	}
}

// Take returns the entities changed since the last Take, sorted, and empties
// the set.
func (c *Changes) Take() []string {
	c.mu.Lock()
	ids := make([]string, 0, len(c.pending))
	for id := range c.pending {
		ids = append(ids, id)
	}
	clear(c.pending)
	c.mu.Unlock()
	sort.Strings(ids)
	return ids
}

// Subscribe returns the changes of the entities want accepts (every entity
// when want is nil), and a cancel func to unsubscribe. want is asked once per
// change, without the store's lock held.
func (s *Store) Subscribe(want func(id string) bool) (*Changes, func()) {
	wake := make(chan struct{}, 1)
	c := &Changes{C: wake, want: want, wake: wake, pending: map[string]struct{}{}}
	return c, s.Join(c)
}

// Join adds this store's changes to c, a subscription to another store,
// with the same want, and returns a cancel func: one subscriber follows
// both.
func (s *Store) Join(c *Changes) func() {
	s.mu.Lock()
	if s.subs == nil {
		s.subs = make(map[int]*Changes)
	}
	id := s.nextSub
	s.nextSub++
	s.subs[id] = c
	s.mu.Unlock()

	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}
