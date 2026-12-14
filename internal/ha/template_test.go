package ha

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

// templateHA is a Home Assistant that answers the client's setup and renders
// templates: each subscription gets a result and then the template's
// current value, and later values as they are set.
type templateHA struct {
	mu    sync.Mutex
	conn  *websocket.Conn
	subs  map[int]string // subscription id → template
	value any
	seen  chan string // the render_template commands' templates
	// last is the connection's last id, and reused the ids that weren't
	// greater, which Home Assistant refuses.
	last   int
	reused []int
}

func (f *templateHA) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	ctx := r.Context()
	wsjson.Write(ctx, conn, map[string]any{"type": "auth_required"})
	var m map[string]any
	wsjson.Read(ctx, conn, &m)
	wsjson.Write(ctx, conn, map[string]any{"type": "auth_ok"})
	f.mu.Lock()
	f.conn, f.subs, f.last = conn, map[int]string{}, 0
	f.mu.Unlock()
	for {
		var m map[string]any
		if err := wsjson.Read(ctx, conn, &m); err != nil {
			return
		}
		id := int(m["id"].(float64))
		f.mu.Lock()
		if id <= f.last {
			f.reused = append(f.reused, id)
		}
		f.last = max(f.last, id)
		f.mu.Unlock()
		switch m["type"] {
		case "get_states":
			f.send(map[string]any{"id": id, "type": "result", "success": true, "result": []any{}})
		case "render_template":
			tpl := m["template"].(string)
			if strings.Contains(tpl, "bad") {
				f.send(map[string]any{"id": id, "type": "result", "success": false, "error": map[string]any{"code": "template_error", "message": "bad template"}})
				f.seen <- tpl
				continue
			}
			f.mu.Lock()
			f.subs[id] = tpl
			v := f.value
			f.mu.Unlock()
			f.send(map[string]any{"id": id, "type": "result", "success": true, "result": nil})
			f.send(map[string]any{"id": id, "type": "event", "event": map[string]any{"result": v, "listeners": map[string]any{}}})
			f.seen <- tpl
		case "unsubscribe_events":
			f.send(map[string]any{"id": id, "type": "result", "success": true, "result": nil})
			f.mu.Lock()
			delete(f.subs, int(m["subscription"].(float64)))
			f.mu.Unlock()
		default:
			f.send(map[string]any{"id": id, "type": "result", "success": true, "result": nil})
		}
	}
}

func (f *templateHA) send(m map[string]any) {
	f.mu.Lock()
	c := f.conn
	f.mu.Unlock()
	wsjson.Write(context.Background(), c, m)
}

// set gives every subscription a new result.
func (f *templateHA) set(v any) {
	f.mu.Lock()
	f.value = v
	ids := make([]int, 0, len(f.subs))
	for id := range f.subs {
		ids = append(ids, id)
	}
	f.mu.Unlock()
	for _, id := range ids {
		f.send(map[string]any{"id": id, "type": "event", "event": map[string]any{"result": v, "listeners": map[string]any{}}})
	}
}

// A template is rendered by Home Assistant, its results reported as they
// change, subscribed again after a reconnect, and its error reported.
func TestRenderTemplate(t *testing.T) {
	f := &templateHA{value: "nemesis-blue", seen: make(chan string, 8)}
	ts := httptest.NewServer(f)
	defer ts.Close()
	c := NewLive("ws"+strings.TrimPrefix(ts.URL, "http"), "token", slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	results := make(chan TemplateResult, 8)
	stop := c.RenderTemplate("{{ states('input_select.x') }}", map[string]any{"variables": map[string]any{"a": 1}}, func(r TemplateResult) { results <- r })
	go c.Run(ctx)
	next := func() TemplateResult {
		t.Helper()
		select {
		case r := <-results:
			return r
		case <-time.After(10 * time.Second):
			t.Fatal("no result")
		}
		return TemplateResult{}
	}
	if r := next(); r.Value != "nemesis-blue" || r.Error != "" {
		t.Fatalf("first result %+v", r)
	}
	<-f.seen
	f.set(42.0)
	if r := next(); r.Value != "42" {
		t.Errorf("a number: %+v", r)
	}
	// The connection drops: the client subscribes again.
	f.mu.Lock()
	f.conn.Close(websocket.StatusGoingAway, "")
	f.mu.Unlock()
	select {
	case <-f.seen:
	case <-time.After(10 * time.Second):
		t.Fatal("not subscribed again after a reconnect")
	}
	if r := next(); r.Value != "42" {
		t.Errorf("after the reconnect: %+v", r)
	}
	stop()
	time.Sleep(50 * time.Millisecond)
	f.mu.Lock()
	n := len(f.subs)
	f.mu.Unlock()
	if n != 0 {
		t.Errorf("%d subscriptions after cancel", n)
	}

	bad := make(chan TemplateResult, 1)
	c.RenderTemplate("{{ bad", nil, func(r TemplateResult) { bad <- r })
	select {
	case r := <-bad:
		if !strings.Contains(r.Error, "bad template") {
			t.Errorf("error: %+v", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no error reported")
	}
}

// A result is text as LCARdS gives it, JavaScript's String.
func TestTemplateText(t *testing.T) {
	for raw, want := range map[string]string{
		`"blue"`: "blue", `2`: "2", `0.5`: "0.5", `true`: "true", `null`: "null",
		`[1,"a",null]`: "1,a,", `{"a":1}`: "[object Object]", `1e21`: "1000000000000000000000",
	} {
		if got := TemplateText(json.RawMessage(raw)); got != want {
			t.Errorf("%s: %q, want %q", raw, got, want)
		}
	}
}

// An error event reports an error; a warning doesn't.
func TestTemplateErrorEvents(t *testing.T) {
	c := NewLive("ws://x", "t", slog.New(slog.NewTextHandler(io.Discard, nil)))
	var got []TemplateResult
	sub := &templateSub{report: func(r TemplateResult) { got = append(got, r) }}
	c.tmpls = map[*templateSub]bool{sub: true}
	c.tmplByID = map[int]*templateSub{7: sub}
	for _, raw := range []string{
		`{"id":7,"type":"event","event":{"error":"UndefinedError: x","level":"ERROR"}}`,
		`{"id":7,"type":"event","event":{"error":"x is undefined","level":"WARNING"}}`,
		`{"id":7,"type":"event","event":{"result":"ok","listeners":{}}}`,
	} {
		var m wsMsg
		json.Unmarshal([]byte(raw), &m)
		c.handle(m)
	}
	if len(got) != 2 || got[0].Error != "UndefinedError: x" || got[1].Value != "ok" {
		t.Errorf("reported %+v", got)
	}
}

// The mock renders {{ states('…') }}, following the state, and no other
// template.
func TestMockRenderTemplate(t *testing.T) {
	m := NewMock()
	m.store.Set(State{EntityID: "input_text.msg", State: "hello"})
	results := make(chan TemplateResult, 4)
	stop := m.RenderTemplate("{{ states('input_text.msg') }}", nil, func(r TemplateResult) { results <- r })
	defer stop()
	if r := <-results; r.Value != "hello" {
		t.Errorf("first: %+v", r)
	}
	m.store.Set(State{EntityID: "input_text.msg", State: "bye"})
	if r := <-results; r.Value != "bye" {
		t.Errorf("after the change: %+v", r)
	}
	other := make(chan TemplateResult, 1)
	m.RenderTemplate("{{ 1 + 1 }}", nil, func(r TemplateResult) { other <- r })
	if r := <-other; !strings.Contains(r.Error, "need Home Assistant") {
		t.Errorf("another template: %+v", r)
	}
}

// Ids go out in order, whoever sends: the setup's, requests' and
// templates' (Home Assistant refuses one no greater than the last).
func TestIDsIncrease(t *testing.T) {
	f := &templateHA{value: "x", seen: make(chan string, 64)}
	ts := httptest.NewServer(f)
	defer ts.Close()
	c := NewLive("ws"+strings.TrimPrefix(ts.URL, "http"), "token", slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.OnLCARdSEvent(func(LCARdSEvent) {})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.Run(ctx)
	for !c.connected.Load() {
		time.Sleep(time.Millisecond)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			rctx, rcancel := context.WithTimeout(ctx, 5*time.Second)
			defer rcancel()
			c.request(rctx, map[string]any{"type": "ping"})
		}()
		go func() {
			defer wg.Done()
			got := make(chan struct{}, 1)
			stop := c.RenderTemplate(fmt.Sprintf("{{ %d }}", i), nil, func(TemplateResult) {
				select {
				case got <- struct{}{}:
				default:
				}
			})
			<-got // its own first result
			stop()
		}()
	}
	wg.Wait()
	time.Sleep(100 * time.Millisecond)
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reused) > 0 {
		t.Errorf("ids sent out of order: %v", f.reused)
	}
}
