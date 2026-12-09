package ha

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MockSource fabricates plausible entity data for offline development: any
// entity read is lazily seeded, and a background loop drifts a subset of values
// on each tick.
type MockSource struct {
	store *Store

	mu     sync.Mutex
	ranges map[string][2]float64 // entity → [min, max] its displays show
}

// NewMock returns a mock source with an empty store.
func NewMock() *MockSource {
	return &MockSource{store: NewStore(), ranges: map[string][2]float64{}}
}

// HintRange keeps an entity's fabricated values within [min, max], the range
// a bar or meter shows it on, so mock dashboards show partial fills that move
// rather than values pinned at a limit. A value already outside is reseeded.
func (m *MockSource) HintRange(id string, min, max float64) {
	if max <= min {
		return
	}
	m.mu.Lock()
	m.ranges[id] = [2]float64{min, max}
	m.mu.Unlock()
	if st, ok := m.store.Get(id); ok {
		if f, err := strconv.ParseFloat(st.State, 64); err != nil || f < min || f > max {
			st.State = mockSeedValue(entityRand(id), id, [2]float64{min, max}, true)
			st.LastUpdated = time.Now().UTC()
			m.store.Set(st)
		}
	}
}

func (m *MockSource) rangeOf(id string) ([2]float64, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.ranges[id]
	return r, ok
}

// State lazily fabricates an unknown entity, then returns it (ok always true).
func (m *MockSource) State(id string) (State, bool) {
	if st, ok := m.store.Get(id); ok {
		return st, true
	}
	rnd := entityRand(id)
	r, ranged := m.rangeOf(id)
	st := State{
		EntityID:    id,
		State:       mockSeedValue(rnd, id, r, ranged),
		LastUpdated: time.Now().UTC(),
	}
	st.Attributes = mockAttributes(rnd, id, st.State)
	m.store.Set(st)
	return st, true
}

// All returns every fabricated state, sorted by entity_id.
func (m *MockSource) All() []State { return m.store.All() }

// Subscribe forwards to the underlying store.
func (m *MockSource) Subscribe() (<-chan string, func()) { return m.store.Subscribe() }

// CallService applies common on/off-style services, and the services a
// slider sets a value with, to the targeted entities so the mock UI reflects
// control actions offline. Unrecognized services are accepted as no-ops.
func (m *MockSource) CallService(domain, service string, data, target map[string]any) error {
	for _, id := range targetEntities(target) {
		st, _ := m.State(id) // ensure seeded
		if setValue(&st, service, data) {
			st.LastUpdated = time.Now().UTC()
			m.store.Set(st)
			continue
		}
		switch service {
		case "turn_on":
			st.State = "on"
		case "turn_off":
			st.State = "off"
		case "toggle":
			if st.State == "on" {
				st.State = "off"
			} else {
				st.State = "on"
			}
		case "lock":
			st.State = "locked"
		case "unlock":
			st.State = "unlocked"
		case "open_cover", "open_valve":
			st.State = "open"
		case "close_cover", "close_valve":
			st.State = "closed"
		default:
			continue
		}
		if domainOf(id) == "light" {
			st.Attributes = lightAttributes(st.Attributes, st.State == "on")
		}
		st.LastUpdated = time.Now().UTC()
		m.store.Set(st)
	}
	return nil
}

// lightAttributes are a light's attributes as Home Assistant keeps them: a
// light that is on has a brightness, full if it had none; one that is off
// has none.
func lightAttributes(attrs map[string]any, on bool) map[string]any {
	out := make(map[string]any, len(attrs)+1)
	for k, a := range attrs {
		out[k] = a
	}
	if !on {
		delete(out, "brightness")
	} else if _, ok := out["brightness"]; !ok {
		out["brightness"] = 255.0
	}
	return out
}

// valueFields are the service data a slider sets a value with, and the
// attribute each sets: a light's brightness, a cover's position …
var valueFields = map[string]string{
	"brightness": "brightness", "color_temp_kelvin": "color_temp_kelvin",
	"position": "current_position", "tilt_position": "current_tilt_position",
	"percentage": "percentage", "temperature": "temperature",
	"target_temp_low": "target_temp_low", "target_temp_high": "target_temp_high",
	"humidity": "humidity", "volume_level": "volume_level",
}

// setValue applies a service that sets a value: set_value sets the state
// (input_number, number); the rest set attributes. It reports whether the
// service was one.
func setValue(st *State, service string, data map[string]any) bool {
	if service == "set_value" {
		if v, ok := data["value"]; ok {
			st.State = fmt.Sprint(v)
			return true
		}
		return false
	}
	set := false
	for field, attr := range valueFields {
		v, ok := data[field]
		if !ok {
			continue
		}
		attrs := make(map[string]any, len(st.Attributes)+1)
		for k, a := range st.Attributes {
			attrs[k] = a
		}
		if service == "set_valve_position" && attr == "current_position" {
			attr = "current_valve_position"
		}
		attrs[attr] = v
		st.Attributes, set = attrs, true
	}
	if !set {
		return false
	}
	switch service {
	case "turn_on":
		st.State = "on"
	case "set_percentage":
		st.State = "on"
		if fmt.Sprint(data["percentage"]) == "0" {
			st.State = "off"
		}
	case "set_cover_position", "set_valve_position":
		st.State = "open"
		if fmt.Sprint(data["position"]) == "0" {
			st.State = "closed"
		}
	}
	return true
}

// targetEntities extracts entity_id(s) from a service target, which HA allows
// to be a single string or a list.
func targetEntities(target map[string]any) []string {
	if target == nil {
		return nil
	}
	switch v := target["entity_id"].(type) {
	case string:
		return []string{v}
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, e := range v {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// Run drifts a random subset (~35%) of known entities on each interval until
// the context is canceled.
func (m *MockSource) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.tick()
		}
	}
}

func (m *MockSource) tick() {
	for _, st := range m.store.All() {
		if rand.Float64() < 0.35 {
			r, ranged := m.rangeOf(st.EntityID)
			st.State = mockDriftValue(st.EntityID, st.State, r, ranged)
			if domainOf(st.EntityID) == "light" {
				st.Attributes = lightAttributes(st.Attributes, st.State == "on")
			}
			st.LastUpdated = time.Now().UTC()
			m.store.Set(st)
		}
	}
}

// entityRand is the random source an entity's first value and attributes
// come from: a function of its id, so every run fabricates the same
// dashboard until values drift.
func entityRand(id string) *rand.Rand {
	return rand.New(rand.NewPCG(mockHash(id, -1), mockHash(id, -2)))
}

// mockStates are plausible states for entities of each domain; a domain not
// listed gets a number.
var mockStates = map[string][]string{
	"binary_sensor":       {"on", "off"},
	"light":               {"on", "off"},
	"switch":              {"on", "off"},
	"input_boolean":       {"on", "off"},
	"fan":                 {"on", "off"},
	"update":              {"on", "off"},
	"lock":                {"locked", "unlocked"},
	"cover":               {"open", "closed"},
	"climate":             {"heat", "cool", "heat_cool", "off"},
	"alarm_control_panel": {"disarmed", "armed_home", "armed_away"},
	"media_player":        {"playing", "paused", "idle"},
	"valve":               {"open", "closed"},
	"humidifier":          {"on", "off"},
}

// mockAttributes are a fresh entity's attributes: those a slider shows, for
// the domains it sets (a light's brightness, a cover's position …).
func mockAttributes(rnd *rand.Rand, id, state string) map[string]any {
	pct := float64(10 + rnd.IntN(81))
	switch domainOf(id) {
	case "light":
		if state == "on" {
			return map[string]any{"brightness": float64(40 + rnd.IntN(216)), "supported_color_modes": []any{"brightness"}}
		}
		return map[string]any{"supported_color_modes": []any{"brightness"}}
	case "cover":
		if state == "closed" {
			pct = 0
		}
		return map[string]any{"current_position": pct}
	case "fan":
		return map[string]any{"percentage": pct, "percentage_step": 1.0}
	case "media_player":
		return map[string]any{"volume_level": pct / 100}
	case "climate", "water_heater":
		return map[string]any{"temperature": float64(18 + rnd.IntN(7)), "min_temp": 7.0, "max_temp": 35.0, "target_temp_step": 0.5}
	case "humidifier":
		return map[string]any{"humidity": pct}
	case "valve":
		if state == "closed" {
			pct = 0
		}
		return map[string]any{"current_valve_position": pct}
	}
	return map[string]any{}
}

// mockSeedValue returns, from rnd, an initial value for a freshly seen entity: one of its
// domain's states, a number within its display range (ranged), or else a
// number from 5 to 95, which reads plausibly as a percentage, a temperature or
// a count.
func mockSeedValue(rnd *rand.Rand, id string, r [2]float64, ranged bool) string {
	if states, ok := mockStates[domainOf(id)]; ok {
		return states[rnd.IntN(len(states))]
	}
	if ranged {
		// stay off the very ends so a fill is visibly partial
		v := r[0] + (r[1]-r[0])*(0.1+0.8*rnd.Float64())
		return strconv.FormatFloat(roundTo(v, 1), 'f', -1, 64)
	}
	return strconv.FormatFloat(roundTo(5+90*rnd.Float64(), 1), 'f', -1, 64)
}

// mockDriftValue returns the next value for an entity: binary sensors flip
// occasionally; numbers drift ±5% (of the range when ranged, clamped to it;
// of the value otherwise); anything else (controls, modes) stays put.
func mockDriftValue(id, prev string, r [2]float64, ranged bool) string {
	if domainOf(id) == "binary_sensor" {
		if rand.Float64() > 0.8 {
			if prev == "on" {
				return "off"
			}
			return "on"
		}
		return prev
	}
	base, err := strconv.ParseFloat(prev, 64)
	if err != nil {
		return prev
	}
	step := rand.Float64()*0.1 - 0.05
	if !ranged {
		return strconv.FormatFloat(roundTo(base*(1+step), 1), 'f', -1, 64)
	}
	v := math.Min(r[1], math.Max(r[0], base+step*(r[1]-r[0])))
	return strconv.FormatFloat(roundTo(v, 1), 'f', -1, 64)
}

func domainOf(id string) string {
	if i := strings.IndexByte(id, '.'); i > 0 {
		return id[:i]
	}
	return ""
}

func roundTo(v float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Round(v*p) / p
}
