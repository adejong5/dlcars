package ha

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// LiveClient is a Source backed by a live Home Assistant WebSocket connection.
// It authenticates, seeds from get_states, subscribes to state_changed, and
// reconnects with backoff.
type LiveClient struct {
	url       string
	token     string
	log       *slog.Logger
	store     *Store
	connected atomic.Bool
	seeded    atomic.Bool // the store holds HA's full state (first get_states done)

	// OnSeed, if set before Run, is called each time the store is (re)filled
	// from HA's full state: on first connect and after each reconnect.
	OnSeed func()

	// HTTPBase is Home Assistant's web address (http://host:8123), where
	// Sound fetches LCARdS's sound files; "": unknown.
	HTTPBase string

	mu     sync.Mutex      // serializes writes and guards conn
	conn   *websocket.Conn // active connection; nil when disconnected
	nextID atomic.Int64    // command id counter (ids 1–3 reserved for setup)

	loc  atomic.Pointer[time.Location] // Home Assistant's time zone, from get_config
	home atomic.Pointer[[2]float64]    // Home Assistant's home latitude and longitude, from get_config

	pendingMu sync.Mutex              // guards pending
	pending   map[int]chan callResult // command id → waiter for HA's result

	onLCARdS func(LCARdSEvent) // lcards_event's handler (lcards.go); nil: none

	// tmpls are the Jinja2 templates kept rendered (template.go), and
	// tmplByID them by their subscription's id on this connection.
	tmplMu   sync.Mutex
	tmpls    map[*templateSub]bool
	tmplByID map[int]*templateSub

	// fcs are the weather forecasts followed (forecast.go), and fcByID
	// them by their subscription's id on this connection.
	fcMu   sync.Mutex
	fcs    map[*forecastSub]bool
	fcByID map[int]*forecastSub

	admin atomic.Int32 // the token's user: 0 not known yet, 1 a user, 2 an administrator

	// startMu guards running, missing and connCtx: whether Home Assistant
	// has finished starting, as get_config last said on this connection,
	// and the entities the last get_states left out that have not come
	// back since. Those are removed once it has: until then an integration
	// still loading has left them out.
	startMu sync.Mutex
	running bool
	missing map[string]bool
	connCtx context.Context // canceled when the connection drops
}

// startupPoll is how often a client asks Home Assistant, while it starts,
// whether it has finished.
const startupPoll = 5 * time.Second

// Admin reports whether the token is a Home Assistant administrator's, once
// known (after the first connect).
func (c *LiveClient) Admin() (admin, known bool) {
	a := c.admin.Load()
	return a == 2, a != 0
}

// callResult carries HA's reply to a command back to the waiting caller.
type callResult struct {
	success bool
	err     string
	result  json.RawMessage
}

// Setup command ids, sent on every connect.
const (
	idGetStates = 1
	idSubscribe = 2
	idGetConfig = 3
	idLCARdS    = 4 // the lcards_event subscription
	idUser      = 5 // auth/current_user: whether the token is an administrator's
)

// NewLive returns a live client for the given WebSocket URL. Build the URL with
// BuildWSURL (standalone) or use SupervisorWSURL (app).
func NewLive(url, token string, log *slog.Logger) *LiveClient {
	c := &LiveClient{
		url:     url,
		token:   token,
		log:     log,
		store:   NewStore(),
		pending: make(map[int]chan callResult),
	}
	c.nextID.Store(idUser)
	return c
}

func (c *LiveClient) State(id string) (State, bool) { return c.store.Get(id) }
func (c *LiveClient) All() []State                  { return c.store.All() }

// Subscribe forwards to the underlying store.
func (c *LiveClient) Subscribe(want func(id string) bool) (*Changes, func()) {
	return c.store.Subscribe(want)
}

// Version counts the changes so far (Store.Version).
func (c *LiveClient) Version() uint64 { return c.store.Version() }

// Seeded reports whether the store has been filled from HA's full state.
func (c *LiveClient) Seeded() bool { return c.seeded.Load() }

// Connected reports whether the WebSocket is currently authenticated.
func (c *LiveClient) Connected() bool { return c.connected.Load() }

// ErrNotConnected is returned by CallService when there is no live connection.
var ErrNotConnected = errors.New("ha: not connected to Home Assistant")

var errAuthInvalid = errors.New("ha: auth_invalid (check HA_TOKEN)")

// CallService invokes a Home Assistant service and waits for HA's result,
// returning an error if HA reports failure, the connection is down, or the
// reply times out. The resulting state still arrives via the state_changed
// subscription; this just confirms the command was accepted.
func (c *LiveClient) CallService(domain, service string, data, target map[string]any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := map[string]any{"type": "call_service", "domain": domain, "service": service}
	if data != nil {
		cmd["service_data"] = data
	}
	if target != nil {
		cmd["target"] = target
	}
	if _, err := c.request(ctx, cmd); err != nil {
		return fmt.Errorf("ha: %s.%s: %w", domain, service, err)
	}
	return nil
}

// request sends a command (its "id" is added) and waits for HA's result.
func (c *LiveClient) request(ctx context.Context, cmd map[string]any) (json.RawMessage, error) {
	ch := make(chan callResult, 1)
	// The id is taken with the connection's lock held, so ids go out in
	// the order they are taken: Home Assistant refuses one no greater
	// than the last.
	c.mu.Lock()
	if c.conn == nil {
		c.mu.Unlock()
		return nil, ErrNotConnected
	}
	id := int(c.nextID.Add(1))
	cmd["id"] = id
	c.pendingMu.Lock()
	c.pending[id] = ch
	c.pendingMu.Unlock()
	defer func() {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
	}()
	wctx, wcancel := context.WithTimeout(ctx, 5*time.Second)
	err := wsjson.Write(wctx, c.conn, cmd)
	wcancel()
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}

	select {
	case res := <-ch:
		if !res.success {
			return nil, fmt.Errorf("failed: %s", res.err)
		}
		return res.result, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("timed out awaiting %v result: %w", cmd["type"], ctx.Err())
	}
}

// Run maintains the connection until ctx is canceled, reconnecting with
// exponential backoff (3s..60s). A bad token stops the loop — retrying it is
// pointless and noisy.
func (c *LiveClient) Run(ctx context.Context) {
	attempt := 0
	for ctx.Err() == nil {
		err := c.connectOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		if errors.Is(err, errAuthInvalid) {
			c.log.Error("HA auth invalid; not reconnecting", "err", err)
			return
		}
		delay := backoff(attempt)
		attempt++
		c.log.Warn("HA disconnected; reconnecting", "in", delay.String(), "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
	}
}

func (c *LiveClient) connectOnce(ctx context.Context) error {
	conn, _, err := websocket.Dial(ctx, c.url, nil)
	if err != nil {
		return err
	}
	defer conn.Close(websocket.StatusNormalClosure, "")
	conn.SetReadLimit(32 << 20) // get_states can be large (hundreds of entities)

	if err := authenticate(ctx, conn, c.token); err != nil {
		return err
	}

	cctx, ccancel := context.WithCancel(ctx)
	defer ccancel()
	c.startMu.Lock()
	c.running, c.missing, c.connCtx = false, nil, cctx
	c.startMu.Unlock()

	c.connected.Store(true)
	defer c.connected.Store(false)
	c.log.Info("connected to HA", "url", c.url)

	// Seed current states, subscribe to changes, and learn the time zone.
	if err := wsjson.Write(ctx, conn, cmdMsg{ID: idGetStates, Type: "get_states"}); err != nil {
		return err
	}
	if err := wsjson.Write(ctx, conn, cmdMsg{ID: idSubscribe, Type: "subscribe_events", EventType: "state_changed"}); err != nil {
		return err
	}
	if err := wsjson.Write(ctx, conn, cmdMsg{ID: idGetConfig, Type: "get_config"}); err != nil {
		return err
	}
	// Home Assistant refuses an id no greater than the last: in order.
	if c.onLCARdS != nil {
		if err := wsjson.Write(ctx, conn, cmdMsg{ID: idLCARdS, Type: "subscribe_events", EventType: "lcards_event"}); err != nil {
			return err
		}
	}
	if err := wsjson.Write(ctx, conn, cmdMsg{ID: idUser, Type: "auth/current_user"}); err != nil {
		return err
	}

	// Publish the connection so CallService can write to it.
	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		c.conn = nil
		c.mu.Unlock()
		c.failPending() // unblock any in-flight CallService waiters
		c.dropTemplateIDs()
		c.dropForecastIDs()
	}()
	c.subscribeTemplates()
	c.subscribeForecasts()

	for {
		var msg wsMsg
		if err := wsjson.Read(ctx, conn, &msg); err != nil {
			return err
		}
		c.handle(msg)
	}
}

// authenticate performs HA's handshake: auth_required → auth → auth_ok |
// auth_invalid.
func authenticate(ctx context.Context, conn *websocket.Conn, token string) error {
	var m wsMsg
	if err := wsjson.Read(ctx, conn, &m); err != nil {
		return err
	}
	if err := wsjson.Write(ctx, conn, authMsg{Type: "auth", AccessToken: token}); err != nil {
		return err
	}
	if err := wsjson.Read(ctx, conn, &m); err != nil {
		return err
	}
	switch m.Type {
	case "auth_ok":
		return nil
	case "auth_invalid":
		return errAuthInvalid
	}
	return fmt.Errorf("ha: unexpected auth reply %q", m.Type)
}

// handle applies one decoded message to the store. It performs no I/O, so it is
// unit-tested directly with captured fixtures.
func (c *LiveClient) handle(m wsMsg) {
	if (m.Type == "result" || m.Type == "event") && (c.templateMessage(m) || c.forecastMessage(m)) {
		return
	}
	switch m.Type {
	case "result":
		if m.ID == idGetConfig && m.Success != nil && *m.Success {
			c.setTimeZone(m.Result)
			c.coreState(m.Result)
			return
		}
		if m.ID == idUser && m.Success != nil && *m.Success {
			var u struct {
				IsAdmin bool `json:"is_admin"`
			}
			if json.Unmarshal(m.Result, &u) == nil {
				if u.IsAdmin {
					c.admin.Store(2)
				} else {
					c.admin.Store(1)
				}
				c.log.Info("Home Assistant token", "administrator", u.IsAdmin)
			}
			return
		}
		if m.ID == idGetStates && len(m.Result) > 0 {
			var states []State
			if err := json.Unmarshal(m.Result, &states); err != nil {
				c.log.Warn("get_states decode failed", "err", err)
				return
			}
			// An entity removed while the connection was down goes too,
			// once Home Assistant has finished starting (removeMissing).
			has := make(map[string]bool, len(states))
			for _, st := range states {
				has[st.EntityID] = true
			}
			missing := map[string]bool{}
			for _, st := range c.store.All() {
				if !has[st.EntityID] {
					missing[st.EntityID] = true
				}
			}
			c.startMu.Lock()
			c.missing = missing
			running := c.running
			c.startMu.Unlock()
			for _, st := range states {
				c.store.Set(st)
			}
			if running {
				c.removeMissing()
			}
			c.log.Info("seeded states from HA", "count", len(states))
			c.seeded.Store(true)
			if c.OnSeed != nil {
				c.OnSeed()
			}
			return
		}
		// Deliver to a waiting CallService, if any.
		c.pendingMu.Lock()
		ch, waiting := c.pending[m.ID]
		c.pendingMu.Unlock()
		if waiting {
			ch <- callResult{success: m.Success != nil && *m.Success, err: errText(m.Error), result: m.Result}
			return
		}
		if m.Success != nil && !*m.Success {
			if m.ID == idLCARdS {
				c.log.Warn("LCARdS actions aimed at consoles need a Home Assistant admin token; they reach no console", "error", errText(m.Error))
				return
			}
			c.log.Warn("HA command failed", "id", m.ID, "error", errText(m.Error))
		}
	case "event":
		if m.Event == nil {
			return
		}
		switch m.Event.EventType {
		case "state_changed":
			// No new state: Home Assistant has removed the entity (deleted,
			// disabled, renamed, or its integration unloaded).
			var d struct {
				EntityID string `json:"entity_id"`
				NewState *State `json:"new_state"`
			}
			if json.Unmarshal(m.Event.Data, &d) != nil {
				return
			}
			c.startMu.Lock()
			delete(c.missing, d.EntityID) // back, or removed here
			c.startMu.Unlock()
			if d.NewState != nil {
				c.store.Set(*d.NewState)
			} else if d.EntityID != "" {
				c.store.Remove(d.EntityID)
			}
		case "lcards_event":
			var e LCARdSEvent
			if err := json.Unmarshal(m.Event.Data, &e); err != nil {
				c.log.Warn("lcards_event decode failed", "err", err)
				return
			}
			if c.onLCARdS != nil {
				c.onLCARdS(e)
			}
		}
	}
}

// coreState reads Home Assistant's state from a get_config result: once
// it is RUNNING, the entities missing from get_states are removed; until
// then waitRunning asks again.
func (c *LiveClient) coreState(result json.RawMessage) {
	var cfg struct {
		State string `json:"state"`
	}
	if json.Unmarshal(result, &cfg) != nil {
		return
	}
	if cfg.State == "" || cfg.State == "RUNNING" { // "": too old to say
		c.startMu.Lock()
		c.running = true
		c.startMu.Unlock()
		c.removeMissing()
		return
	}
	c.log.Info("Home Assistant is starting", "state", cfg.State)
	c.startMu.Lock()
	ctx := c.connCtx
	c.startMu.Unlock()
	if ctx != nil {
		go c.waitRunning(ctx)
	}
}

// waitRunning asks get_config every startupPoll until Home Assistant has
// finished starting or the connection drops.
func (c *LiveClient) waitRunning(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(startupPoll):
		}
		rctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		res, err := c.request(rctx, map[string]any{"type": "get_config"})
		cancel()
		if errors.Is(err, ErrNotConnected) {
			return
		}
		var cfg struct {
			State string `json:"state"`
		}
		if err == nil && json.Unmarshal(res, &cfg) == nil && (cfg.State == "" || cfg.State == "RUNNING") {
			c.log.Info("Home Assistant has started")
			c.coreState(res)
			return
		}
	}
}

// removeMissing removes the entities the last get_states left out that
// have not come back since.
func (c *LiveClient) removeMissing() {
	c.startMu.Lock()
	missing := c.missing
	c.missing = nil
	c.startMu.Unlock()
	for id := range missing {
		c.store.Remove(id)
	}
}

// SupervisorWSURL is the HA WebSocket endpoint when running as an app: the
// Supervisor proxies to Home Assistant Core, authenticated with SUPERVISOR_TOKEN.
const SupervisorWSURL = "ws://supervisor/core/websocket"

// BuildWSURL builds the standalone HA WebSocket URL. host may omit the port
// (defaults to :8123).
func BuildWSURL(host string, ssl bool) string {
	proto := "ws"
	if ssl {
		proto = "wss"
	}
	return fmt.Sprintf("%s://%s/api/websocket", proto, normalizeHost(host))
}

// BuildHTTPURL is Home Assistant's web address for a host, as BuildWSURL's.
func BuildHTTPURL(host string, ssl bool) string {
	proto := "http"
	if ssl {
		proto = "https"
	}
	return fmt.Sprintf("%s://%s", proto, normalizeHost(host))
}

// normalizeHost appends the default HA port when none is given.
func normalizeHost(host string) string {
	if host == "" || strings.Contains(host, ":") {
		return host
	}
	return host + ":8123"
}

// failPending notifies any in-flight CallService waiters that the connection
// dropped, so they return promptly instead of waiting out the timeout.
func (c *LiveClient) failPending() {
	c.pendingMu.Lock()
	for id, ch := range c.pending {
		select {
		case ch <- callResult{err: "connection lost"}:
		default:
		}
		delete(c.pending, id)
	}
	c.pendingMu.Unlock()
}

// backoff returns 3s, 6s, 12s, … capped at 60s.
func backoff(attempt int) time.Duration {
	d := (3 * time.Second) << attempt
	if d <= 0 || d > 60*time.Second {
		return 60 * time.Second
	}
	return d
}

// ── wire types ──────────────────────────────────────────────

type authMsg struct {
	Type        string `json:"type"`
	AccessToken string `json:"access_token"`
}

type cmdMsg struct {
	ID        int    `json:"id"`
	Type      string `json:"type"`
	EventType string `json:"event_type,omitempty"`
}

type wsMsg struct {
	Type    string          `json:"type"`
	ID      int             `json:"id"`
	Success *bool           `json:"success"`
	Result  json.RawMessage `json:"result"`
	Event   *wsEvent        `json:"event"`
	Error   *wsError        `json:"error"`
	Message string          `json:"message"`
}

type wsError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func errText(e *wsError) string {
	if e == nil {
		return ""
	}
	return e.Code + ": " + e.Message
}

type wsEvent struct {
	EventType string          `json:"event_type"`
	Data      json.RawMessage `json:"data"`
	// A template's (render_template): its result, or its error and how bad
	// it is (ERROR, WARNING).
	Result        json.RawMessage `json:"result"`
	TemplateError string          `json:"error"`
	Level         string          `json:"level"`
	// A forecast's (weather/subscribe_forecast): its entries.
	Forecast json.RawMessage `json:"forecast"`
}
