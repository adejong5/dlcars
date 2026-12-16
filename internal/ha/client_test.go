package ha

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testClient() *LiveClient {
	return &LiveClient{store: NewStore(), log: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func TestHandleGetStatesResult(t *testing.T) {
	c := testClient()
	raw := `{"id":1,"type":"result","success":true,"result":[
	  {"entity_id":"switch.demo_outlet","state":"off","attributes":{"friendly_name":"Demo Outlet"}},
	  {"entity_id":"sensor.demo_temperature","state":"72.68","attributes":{}}
	]}`
	var m wsMsg
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	c.handle(m)

	if st, ok := c.store.Get("switch.demo_outlet"); !ok || st.State != "off" {
		t.Fatalf("demo switch not seeded: %+v ok=%v", st, ok)
	}
	if st, _ := c.store.Get("sensor.demo_temperature"); st.State != "72.68" {
		t.Fatalf("temperature not seeded: %q", st.State)
	}
}

func TestHandleStateChangedEvent(t *testing.T) {
	c := testClient()
	c.store.Set(State{EntityID: "switch.demo_outlet", State: "off"})

	raw := `{"id":2,"type":"event","event":{"event_type":"state_changed","data":{
	  "entity_id":"switch.demo_outlet",
	  "new_state":{"entity_id":"switch.demo_outlet","state":"on","attributes":{}},
	  "old_state":{"entity_id":"switch.demo_outlet","state":"off","attributes":{}}
	}}}`
	var m wsMsg
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	c.handle(m)

	if st, _ := c.store.Get("switch.demo_outlet"); st.State != "on" {
		t.Fatalf("event did not update state, got %q", st.State)
	}
}

// A state_changed without a new state is Home Assistant removing the
// entity: it goes from the store, and its subscribers hear.
func TestHandleEntityRemoved(t *testing.T) {
	c := testClient()
	c.store.grace = 0
	c.store.Set(State{EntityID: "switch.demo_outlet", State: "off"})
	c.store.Set(State{EntityID: "light.bridge", State: "on"})
	changes, cancel := c.store.Subscribe(nil)
	defer cancel()

	raw := `{"id":2,"type":"event","event":{"event_type":"state_changed","data":{
	  "entity_id":"switch.demo_outlet",
	  "new_state":null,
	  "old_state":{"entity_id":"switch.demo_outlet","state":"off","attributes":{}}
	}}}`
	var m wsMsg
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	c.handle(m)

	if c.store.Has("switch.demo_outlet") {
		t.Error("the removed entity is still in the store")
	}
	if !c.store.Has("light.bridge") {
		t.Error("another entity went with it")
	}
	if got := changes.Take(); len(got) != 1 || got[0] != "switch.demo_outlet" {
		t.Errorf("subscribers heard %v, want the removed entity", got)
	}
}

// handleJSON decodes raw as a message and handles it.
func handleJSON(t *testing.T, c *LiveClient, raw string) {
	t.Helper()
	var m wsMsg
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatal(err)
	}
	c.handle(m)
}

const configRunning = `{"id":3,"type":"result","success":true,"result":{"time_zone":"UTC","state":"RUNNING"}}`

// The states Home Assistant gives after a reconnect are all it has, once
// it has finished starting: an entity removed while the connection was
// down goes.
func TestHandleReseedRemoves(t *testing.T) {
	for _, configFirst := range []bool{false, true} {
		c := testClient()
		c.store.grace = 0
		c.store.Set(State{EntityID: "switch.demo_outlet", State: "off"})
		c.store.Set(State{EntityID: "light.bridge", State: "on", Attributes: map[string]any{}})
		changes, cancel := c.store.Subscribe(nil)

		if configFirst {
			handleJSON(t, c, configRunning)
		}
		handleJSON(t, c, `{"id":1,"type":"result","success":true,"result":[
		  {"entity_id":"light.bridge","state":"on","attributes":{}}
		]}`)
		if !configFirst {
			handleJSON(t, c, configRunning)
		}

		if c.store.Has("switch.demo_outlet") {
			t.Errorf("config first %v: an entity Home Assistant no longer has is still in the store", configFirst)
		}
		if got := changes.Take(); len(got) != 1 || got[0] != "switch.demo_outlet" {
			t.Errorf("config first %v: subscribers heard %v, want only the removed entity", configFirst, got)
		}
		cancel()
	}
}

// While Home Assistant starts, an entity get_states leaves out may belong
// to an integration still loading: it stays until Home Assistant has
// started, and goes then only if it hasn't come back.
func TestHandleReseedWaitsForStart(t *testing.T) {
	c := testClient()
	c.store.grace = 0
	c.store.Set(State{EntityID: "switch.demo_outlet", State: "off"})
	c.store.Set(State{EntityID: "sensor.demo_temperature", State: "20"})
	c.store.Set(State{EntityID: "light.bridge", State: "on", Attributes: map[string]any{}})
	changes, cancel := c.store.Subscribe(nil)
	defer cancel()

	handleJSON(t, c, `{"id":1,"type":"result","success":true,"result":[
	  {"entity_id":"light.bridge","state":"on","attributes":{}}
	]}`)
	handleJSON(t, c, `{"id":3,"type":"result","success":true,"result":{"time_zone":"UTC","state":"STARTING"}}`)
	if !c.store.Has("switch.demo_outlet") || !c.store.Has("sensor.demo_temperature") {
		t.Fatal("an entity went while Home Assistant was starting")
	}
	if got := changes.Take(); len(got) != 0 {
		t.Errorf("while starting: heard %v", got)
	}

	// The sensor's integration loads, with the same state.
	handleJSON(t, c, `{"id":2,"type":"event","event":{"event_type":"state_changed","data":{
	  "entity_id":"sensor.demo_temperature",
	  "new_state":{"entity_id":"sensor.demo_temperature","state":"20"},
	  "old_state":null
	}}}`)
	c.coreState(json.RawMessage(`{"state":"RUNNING"}`))

	if !c.store.Has("sensor.demo_temperature") {
		t.Error("an entity that came back while starting was removed")
	}
	if c.store.Has("switch.demo_outlet") {
		t.Error("an entity that never came back is still there")
	}
	if got := changes.Take(); len(got) != 1 || got[0] != "switch.demo_outlet" {
		t.Errorf("heard %v, want only the removed entity", got)
	}
}

func TestHandleIgnoresOtherResults(t *testing.T) {
	c := testClient()
	// the subscribe_events ack (id 2) must not be treated as states
	raw := `{"id":2,"type":"result","success":true,"result":null}`
	var m wsMsg
	_ = json.Unmarshal([]byte(raw), &m)
	c.handle(m)
	if len(c.store.All()) != 0 {
		t.Fatalf("non-get_states result populated the store: %v", c.store.All())
	}
}

func TestHandleDeliversCallResult(t *testing.T) {
	c := testClient()
	c.pending = map[int]chan callResult{}

	// success
	ch := make(chan callResult, 1)
	c.pending[6] = ch
	ok := true
	c.handle(wsMsg{Type: "result", ID: 6, Success: &ok})
	if res := <-ch; !res.success {
		t.Fatalf("want success, got %+v", res)
	}

	// failure carries the error text
	ch2 := make(chan callResult, 1)
	c.pending[7] = ch2
	no := false
	c.handle(wsMsg{Type: "result", ID: 7, Success: &no, Error: &wsError{Code: "not_found", Message: "nope"}})
	if res := <-ch2; res.success || res.err == "" {
		t.Fatalf("want failure with error text, got %+v", res)
	}
}

func TestBuildWSURL(t *testing.T) {
	if got := BuildWSURL("192.168.1.100", false); got != "ws://192.168.1.100:8123/api/websocket" {
		t.Fatalf("standalone url: %q", got)
	}
	if got := BuildWSURL("ha.local:8123", true); got != "wss://ha.local:8123/api/websocket" {
		t.Fatalf("ssl url: %q", got)
	}
	if SupervisorWSURL != "ws://supervisor/core/websocket" {
		t.Fatalf("supervisor url: %q", SupervisorWSURL)
	}
}

func TestNormalizeHost(t *testing.T) {
	if got := normalizeHost("192.168.1.100"); got != "192.168.1.100:8123" {
		t.Fatalf("default port not applied: %q", got)
	}
	if got := normalizeHost("ha.local:8123"); got != "ha.local:8123" {
		t.Fatalf("explicit port changed: %q", got)
	}
	if got := normalizeHost(""); got != "" {
		t.Fatalf("empty host should stay empty: %q", got)
	}
}

func TestBackoff(t *testing.T) {
	cases := map[int]string{0: "3s", 1: "6s", 2: "12s", 3: "24s", 4: "48s", 5: "1m0s", 99: "1m0s"}
	for attempt, want := range cases {
		if got := backoff(attempt).String(); got != want {
			t.Fatalf("backoff(%d) = %s, want %s", attempt, got, want)
		}
	}
}

// An lcards_event reaches its handler; LCARdS's browsers' rule decides who
// it is for.
func TestLCARdSEvent(t *testing.T) {
	c := NewLive("ws://x", "t", slog.New(slog.NewTextHandler(io.Discard, nil)))
	var got LCARdSEvent
	c.OnLCARdSEvent(func(e LCARdSEvent) { got = e })
	var m wsMsg
	if err := json.Unmarshal([]byte(`{"type":"event","id":4,"event":{"event_type":"lcards_event","data":{"action":"set_alert_mode","mode":"red_alert","target_device_ids":["d1"]}}}`), &m); err != nil {
		t.Fatal(err)
	}
	c.handle(m)
	if got.Mode != "red_alert" || !got.Targets("d1", "") || got.Targets("d2", "u1") {
		t.Errorf("%+v", got)
	}
	if !(LCARdSEvent{Mode: "red_alert"}).Targets("", "") || !(LCARdSEvent{UserIDs: []string{"u1"}}).Targets("d9", "u1") {
		t.Error("broadcast or user aim missed")
	}
	users, err := decodeUsers([]byte(`[{"id":"b","name":"Bo","is_active":true},{"id":"s","name":"Supervisor","is_active":true,"system_generated":true},{"id":"x","name":"Gone","is_active":false},{"id":"a","name":"al","is_active":true}]`))
	if err != nil || len(users) != 2 || users[0].Name != "al" || users[1].ID != "b" {
		t.Errorf("users %v %v", users, err)
	}
}

// auth/current_user's answer says whether the token is an administrator's.
func TestHandleCurrentUser(t *testing.T) {
	c := testClient()
	if _, known := c.Admin(); known {
		t.Fatal("known before Home Assistant answered")
	}
	for raw, want := range map[string]bool{
		`{"id":5,"type":"result","success":true,"result":{"id":"u1","name":"dlcars","is_owner":false,"is_admin":false}}`:    false,
		`{"id":5,"type":"result","success":true,"result":{"id":"u2","name":"Supervisor","is_owner":false,"is_admin":true}}`: true,
	} {
		var m wsMsg
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		c.handle(m)
		if admin, known := c.Admin(); !known || admin != want {
			t.Errorf("%s: admin %v known %v", raw, admin, known)
		}
	}
}

// A decoded sound path has no % left; LCARdS's settings may name one with
// valid escapes, which decode to such a path.
func TestSoundPathAndURL(t *testing.T) {
	for p, want := range map[string]bool{
		"/lcards/sounds/alert.mp3": true, "/local/sounds/red alert.ogg": true,
		"/local/%2e%2e/secrets.mp3": false, "/local/../secrets.mp3": false, "/local/100%.mp3": false,
		"/config/secrets.mp3": false, "/local/notes.txt": false,
	} {
		if got := SoundPath(p); got != want {
			t.Errorf("SoundPath(%q) = %v, want %v", p, got, want)
		}
	}
	for u, want := range map[string]bool{
		"/local/red%20alert.mp3": true, "/lcards/sounds/alert.mp3": true,
		"/local/%252e%252e/secrets.mp3": false, "/local/%2e%2e/secrets.mp3": false, "/local/100%.mp3": false,
	} {
		if got := SoundURL(u); got != want {
			t.Errorf("SoundURL(%q) = %v, want %v", u, got, want)
		}
	}
}

// Home Assistant gets the sound path as it was checked, escaped; and over
// HTTPS a certificate the client can't verify is refused.
func TestSoundFetch(t *testing.T) {
	var got string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.EscapedPath()
		w.Write([]byte("ID3"))
	})
	plain := httptest.NewServer(h)
	defer plain.Close()
	c := testClient()
	c.HTTPBase = plain.URL
	if _, _, err := c.Sound(context.Background(), "/local/red alert.mp3"); err != nil || got != "/local/red%20alert.mp3" {
		t.Errorf("sent %q: %v", got, err)
	}
	secure := httptest.NewTLSServer(h) // a certificate no one vouches for
	defer secure.Close()
	c.HTTPBase = secure.URL
	if _, _, err := c.Sound(context.Background(), "/local/alert.mp3"); err == nil {
		t.Error("fetched over HTTPS from a server whose certificate isn't trusted")
	}
}
