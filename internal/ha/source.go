package ha

// Source is the read interface the HTTP layer depends on. The mock provider
// and the live HA client both implement it, so handlers are agnostic to where
// state comes from.
type Source interface {
	// State returns the current state for an entity. The mock provider
	// fabricates unknown entities on demand (ok always true); the live client
	// returns ok=false for entities HA has not reported.
	State(id string) (State, bool)

	// All returns every known state, sorted by entity_id.
	All() []State

	// CallService invokes a Home Assistant service (e.g. switch.turn_on). The
	// live client sends it over the WebSocket; the mock applies it optimistically
	// to its own store. data and target may be nil.
	CallService(domain, service string, data, target map[string]any) error

	// Subscribe returns the changes of the entities want accepts (every
	// entity when want is nil) and a cancel func, used by the SSE endpoint
	// to push updates. Changes are coalesced, never dropped (Changes).
	Subscribe(want func(id string) bool) (*Changes, func())

	// Version counts the changes so far (Store.Version): while it stays
	// the same, so does every state.
	Version() uint64
}

// RangeHinter is implemented by sources that fabricate data (the mock). Told
// the range a bar or meter consoles an entity on, it keeps that entity's
// values inside it.
type RangeHinter interface {
	HintRange(id string, min, max float64)
}
