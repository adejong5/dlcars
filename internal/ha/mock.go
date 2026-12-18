package ha

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sort"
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

	mu        sync.Mutex
	ranges    map[string][2]float64      // entity → [min, max] its displays show
	onLCARdS  func(LCARdSEvent)          // lcards_event's handler; nil: none
	lcDevices map[string]map[string]any  // LCARdS's device records, by id
	lcStore   map[string]json.RawMessage // LCARdS's other storage keys

	// SoundDir, if set, is a folder laid out as LCARdS's sounds are
	// (src/assets/sounds: lcards_default/alert_red.mp3, ...), which Sound
	// serves /lcards/sounds/... from; without it the mock has no sounds.
	SoundDir string
}

// NewMock returns a mock source with an empty store.
func NewMock() *MockSource {
	return &MockSource{store: NewStore(), ranges: map[string][2]float64{}, lcDevices: map[string]map[string]any{}}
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

// State lazily fabricates an unknown entity, then returns it. LCARdS's
// helpers are as LCARdS creates them: its alert mode normal and its auto
// switch off; the Alert Mode Lab's, which only the Lab creates, aren't there
// (ok false).
func (m *MockSource) State(id string) (State, bool) {
	if st, ok := m.store.Get(id); ok {
		return st, true
	}
	if strings.HasPrefix(id, "input_number.lcards_alert_lab_") {
		return State{}, false
	}
	if seed, ok := lcardsHelpers[id]; ok {
		st := State{EntityID: id, State: seed.state, Attributes: seed.attrs, LastUpdated: time.Now().UTC()}
		return m.store.Add(st), true
	}
	rnd := entityRand(id)
	r, ranged := m.rangeOf(id)
	st := State{
		EntityID:    id,
		State:       mockSeedValue(rnd, id, r, ranged),
		LastUpdated: time.Now().UTC(),
	}
	st.Attributes = mockAttributes(rnd, id, st.State)
	// Add, not Set: another caller may have set the entity meanwhile.
	return m.store.Add(st), true
}

// All returns every fabricated state, sorted by entity_id.
func (m *MockSource) All() []State { return m.store.All() }

// Admin reports the mock as an administrator's token: it plays LCARdS's
// aimed alerts.
func (m *MockSource) Admin() (admin, known bool) { return true, true }

// Subscribe forwards to the underlying store.
func (m *MockSource) Subscribe(want func(id string) bool) (*Changes, func()) {
	return m.store.Subscribe(want)
}

// Version counts the changes so far (Store.Version).
func (m *MockSource) Version() uint64 { return m.store.Version() }

// CallService applies common on/off-style services, and the services a
// slider sets a value with, to the targeted entities so the mock UI reflects
// control actions offline. Unrecognized services are accepted as no-ops.
func (m *MockSource) CallService(domain, service string, data, target map[string]any) error {
	if domain == "lcards" {
		return m.lcardsAction(service, data)
	}
	if domain == "input_select" && service == "select_option" {
		for _, id := range targetEntities(target) {
			st, _ := m.State(id)
			if opt, ok := data["option"].(string); ok {
				st.State = opt
				st.LastUpdated = time.Now().UTC()
				m.store.Set(st)
			}
		}
		return nil
	}
	for _, id := range targetEntities(target) {
		st, ok := m.State(id) // ensure seeded
		if !ok {              // the Alert Mode Lab's: setting one creates it, as the Lab does
			st = State{EntityID: id, Attributes: map[string]any{}}
		}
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
		if _, helper := lcardsHelpers[st.EntityID]; helper {
			continue // set only by LCARdS's actions
		}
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
	"camera":              {"idle", "streaming"},
	"person":              {"home", "not_home"},
	"weather":             {"sunny", "partlycloudy", "cloudy", "rainy", "snowy", "fog", "windy", "lightning-rainy", "clear-night"},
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
	case "camera", "image":
		// as Home Assistant's: its proxy, with a browser's token
		return map[string]any{"entity_picture": "/api/" + domainOf(id) + "_proxy/" + id + "?token=mock"}
	case "person":
		return map[string]any{"entity_picture": "/local/" + strings.TrimPrefix(id, "person.") + ".svg"}
	case "weather":
		// as Home Assistant's: the forecast isn't an attribute, and
		// supported_features 1 offers a daily one (SubscribeForecast)
		return map[string]any{"temperature": float64(40 + rnd.IntN(45)), "humidity": float64(20 + rnd.IntN(76)),
			"temperature_unit": "°F", "supported_features": 1.0}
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

// lcardsAlertMode is the LCARdS helper that holds the alert mode.
const lcardsAlertMode = "input_select.lcards_alert_mode"

// lcardsHelpers are LCARdS's helpers as LCARdS creates them.
var lcardsHelpers = map[string]struct {
	state string
	attrs map[string]any
}{
	lcardsAlertMode: {"green_alert", map[string]any{"options": []any{
		"green_alert", "red_alert", "yellow_alert", "blue_alert", "gray_alert", "black_alert"}}},
	"input_boolean.lcards_alert_mode_auto_switch": {"off", map[string]any{}},
	"input_text.lcards_alert_message":             {"", map[string]any{"max": 255}},
	"input_boolean.lcards_sound_enabled":          {"off", map[string]any{}},
	"input_boolean.lcards_sound_alerts":           {"on", map[string]any{}},
	"input_number.lcards_sound_volume":            {"0.5", map[string]any{"min": 0, "max": 1, "step": 0.05}},
	"input_select.lcards_sound_scheme":            {"lcards_default", map[string]any{"options": []any{"none", "lcards_default"}}},
}

// lcardsAction does what LCARdS's integration does for its alert actions:
// set the alert mode helper, or aimed at devices or users (by id or name),
// fire an lcards_event for them, and refuse an aim that matches no one.
// The rest are no-ops.
func (m *MockSource) lcardsAction(service string, data map[string]any) error {
	mode := ""
	switch service {
	case "set_alert_mode":
		mode, _ = data["mode"].(string)
	case "red_alert", "yellow_alert", "blue_alert", "gray_alert", "black_alert":
		mode = service
	case "clear_alert":
		mode = "green_alert"
	}
	if mode == "" {
		return nil
	}
	devs, users, aimed := m.lcardsTargets(data)
	if aimed {
		if len(devs) == 0 && len(users) == 0 {
			return errors.New("LCARdS: no device or user matches the target")
		}
		m.mu.Lock()
		f := m.onLCARdS
		m.mu.Unlock()
		if f != nil {
			f(LCARdSEvent{Action: "set_alert_mode", Mode: mode, DeviceIDs: devs, UserIDs: users})
		}
		return nil
	}
	st, _ := m.State(lcardsAlertMode)
	st.State = mode
	st.LastUpdated = time.Now().UTC()
	m.store.Set(st)
	return nil
}

// MockUsers are the mock's Home Assistant users.
var MockUsers = []User{{ID: "mock-user-captain", Name: "Captain"}, {ID: "mock-user-engineer", Name: "Engineer"}}

// lcardsTargets resolves an action's targeting fields as the integration
// does: device names by the records' display_name, user names by the
// users' names, any case. aimed reports whether any field was given.
func (m *MockSource) lcardsTargets(data map[string]any) (devs, users []string, aimed bool) {
	list := func(k string) []string {
		var out []string
		switch v := data[k].(type) {
		case string:
			out = []string{v}
		case []string:
			out = v
		case []any:
			for _, x := range v {
				if s, ok := x.(string); ok {
					out = append(out, s)
				}
			}
		}
		if len(out) > 0 {
			aimed = true
		}
		return out
	}
	devs, users = list("target_device_ids"), list("target_user_ids")
	m.mu.Lock()
	for _, n := range list("target_device_names") {
		for id, rec := range m.lcDevices {
			if dn, _ := rec["display_name"].(string); strings.EqualFold(dn, n) && !contains(devs, id) {
				devs = append(devs, id)
			}
		}
	}
	m.mu.Unlock()
	for _, n := range list("target_user_names") {
		for _, u := range MockUsers {
			if strings.EqualFold(u.Name, n) && !contains(users, u.ID) {
				users = append(users, u.ID)
			}
		}
	}
	sort.Strings(devs)
	return devs, users, aimed
}

func (m *MockSource) OnLCARdSEvent(f func(LCARdSEvent)) {
	m.mu.Lock()
	m.onLCARdS = f
	m.mu.Unlock()
}

func (m *MockSource) RegisterDevice(_ context.Context, id string, data map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := m.lcDevices[id]
	if rec == nil {
		rec = map[string]any{}
		m.lcDevices[id] = rec
	}
	for k, v := range data {
		rec[k] = v
	}
	return nil
}

func (m *MockSource) ForgetDevice(_ context.Context, id string) error {
	m.mu.Lock()
	delete(m.lcDevices, id)
	m.mu.Unlock()
	return nil
}

func (m *MockSource) Users(context.Context) ([]User, error) {
	return append([]User(nil), MockUsers...), nil
}

func (m *MockSource) Storage(_ context.Context, key string) (json.RawMessage, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if id, ok := strings.CutPrefix(key, "_device_"); ok {
		if rec, ok := m.lcDevices[id]; ok {
			return json.Marshal(rec)
		}
	}
	if v, ok := m.lcStore[key]; ok {
		return v, nil
	}
	return json.RawMessage("null"), nil
}

// SetLCARdSStorage sets a key in the mock's LCARdS storage: a global
// setting, or a _user_<id> record.
func (m *MockSource) SetLCARdSStorage(key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.lcStore == nil {
		m.lcStore = map[string]json.RawMessage{}
	}
	m.lcStore[key] = data
	return nil
}

func (m *MockSource) Sound(_ context.Context, path string) ([]byte, string, error) {
	rest, ok := strings.CutPrefix(path, "/lcards/sounds/")
	if !SoundPath(path) || !ok || m.SoundDir == "" {
		return nil, "", fmt.Errorf("the mock has no sound %s", path)
	}
	data, err := os.ReadFile(filepath.Join(m.SoundDir, filepath.FromSlash(rest)))
	if err != nil {
		return nil, "", err
	}
	return data, "audio/mpeg", nil
}

// LCARdSDevice is a device record, as RegisterDevice left it (tests).
func (m *MockSource) LCARdSDevice(id string) (map[string]any, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.lcDevices[id]
	return rec, ok
}
