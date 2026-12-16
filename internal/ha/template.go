package ha

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket/wsjson"
)

// TemplateRenderer is implemented by sources that render Home Assistant's
// Jinja2 templates. Home Assistant renders one again whenever what it
// reads changes, and report hears each result. cancel ends it; it doesn't
// wait for the network.
type TemplateRenderer interface {
	RenderTemplate(template string, variables map[string]any, report func(TemplateResult)) (cancel func())
}

// TemplateResult is a rendered template's result, as text, or why there
// is none.
type TemplateResult struct {
	Value string
	Error string
}

// templateSub is a template the live client keeps rendered, across
// reconnects.
type templateSub struct {
	template  string
	variables map[string]any
	report    func(TemplateResult)
	id        int // its subscription's id on the connection; 0: none
}

// RenderTemplate subscribes to a template's results with render_template,
// which the app's token may use (the REST template API needs an
// administrator's). It subscribes again after each reconnect.
func (c *LiveClient) RenderTemplate(template string, variables map[string]any, report func(TemplateResult)) func() {
	sub := &templateSub{template: template, variables: variables, report: report}
	c.tmplMu.Lock()
	if c.tmpls == nil {
		c.tmpls = map[*templateSub]bool{}
		c.tmplByID = map[int]*templateSub{}
	}
	c.tmpls[sub] = true
	c.tmplMu.Unlock()
	go c.subscribeTemplate(sub)
	return func() {
		c.tmplMu.Lock()
		delete(c.tmpls, sub)
		id := sub.id
		if id != 0 {
			delete(c.tmplByID, id)
		}
		c.tmplMu.Unlock()
		if id != 0 {
			go func() { _ = c.write(map[string]any{"type": "unsubscribe_events", "subscription": id}) }()
		}
	}
}

// subscribeTemplate sends a template's subscription, if connected and it
// has none; a connect sends every template's (subscribeTemplates). The
// connection's lock is held throughout, so a template is subscribed on the
// connection it is marked subscribed on.
func (c *LiveClient) subscribeTemplate(sub *templateSub) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return
	}
	c.tmplMu.Lock()
	if !c.tmpls[sub] || sub.id != 0 {
		c.tmplMu.Unlock()
		return
	}
	id := int(c.nextID.Add(1))
	sub.id = id
	c.tmplByID[id] = sub
	c.tmplMu.Unlock()
	cmd := map[string]any{"id": id, "type": "render_template", "template": sub.template, "report_errors": true}
	if len(sub.variables) > 0 {
		cmd["variables"] = sub.variables
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, c.conn, cmd); err != nil {
		c.log.Warn("render_template", "err", err)
	}
}

// subscribeTemplates sends every template's subscription, on a connect.
func (c *LiveClient) subscribeTemplates() {
	c.tmplMu.Lock()
	subs := make([]*templateSub, 0, len(c.tmpls))
	for s := range c.tmpls {
		subs = append(subs, s)
	}
	c.tmplMu.Unlock()
	for _, s := range subs {
		c.subscribeTemplate(s)
	}
}

// dropTemplateIDs forgets the templates' subscriptions, which end with
// their connection.
func (c *LiveClient) dropTemplateIDs() {
	c.tmplMu.Lock()
	for s := range c.tmpls {
		s.id = 0
	}
	clear(c.tmplByID)
	c.tmplMu.Unlock()
}

// write sends a command on the connection, with the next id, without
// waiting for its result.
func (c *LiveClient) write(cmd map[string]any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return ErrNotConnected
	}
	cmd["id"] = int(c.nextID.Add(1))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return wsjson.Write(ctx, c.conn, cmd)
}

// templateMessage handles a message for a template's subscription, and
// reports whether it was one.
func (c *LiveClient) templateMessage(m wsMsg) bool {
	c.tmplMu.Lock()
	sub := c.tmplByID[m.ID]
	c.tmplMu.Unlock()
	if sub == nil {
		return false
	}
	switch {
	case m.Type == "result" && m.Success != nil && !*m.Success:
		sub.report(TemplateResult{Error: errText(m.Error)})
	case m.Type == "event" && m.Event != nil && m.Event.TemplateError != "":
		if m.Event.Level == "ERROR" || m.Event.Level == "" {
			sub.report(TemplateResult{Error: m.Event.TemplateError})
		}
	case m.Type == "event" && m.Event != nil:
		sub.report(TemplateResult{Value: TemplateText(m.Event.Result)})
	}
	return true
}

// TemplateText is a template's result as text, as LCARdS gives it
// (JavaScript's String): a string as it is, a number as JavaScript writes
// it, a list's items joined by commas.
func TemplateText(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	return jsString(v)
}

func jsString(v any) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case string:
		return v
	case bool:
		return strconv.FormatBool(v)
	case float64:
		if math.IsInf(v, 0) || math.IsNaN(v) {
			return fmt.Sprint(v)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		parts := make([]string, len(v))
		for i, x := range v {
			if x != nil {
				parts[i] = jsString(x)
			}
		}
		return strings.Join(parts, ",")
	}
	return "[object Object]"
}

// mockTemplate is the one form of template the mock renders: a state,
// {{ states('domain.object_id') }}.
var mockTemplate = regexp.MustCompile(`^\{\{-?\s*states\(\s*['"]([a-z0-9_]+\.[a-z0-9_]+)['"]\s*\)\s*-?\}\}$`)

// RenderTemplate renders {{ states('…') }} on the mock's states, again as
// that state changes, before the change's Set returns; any other template
// needs Home Assistant.
func (m *MockSource) RenderTemplate(template string, _ map[string]any, report func(TemplateResult)) func() {
	sm := mockTemplate.FindStringSubmatch(strings.TrimSpace(template))
	if sm == nil {
		report(TemplateResult{Error: "Jinja2 templates need Home Assistant: in mock mode only {{ states('…') }} is rendered"})
		return func() {}
	}
	id := sm[1]
	var mu sync.Mutex
	done := false
	send := func() {
		st, _ := m.State(id)
		mu.Lock()
		defer mu.Unlock()
		if !done {
			report(TemplateResult{Value: st.State})
		}
	}
	// The filter runs on each change, without the store's lock: it sends.
	_, cancel := m.store.Subscribe(func(e string) bool {
		if e == id {
			send()
		}
		return false
	})
	send()
	return func() {
		mu.Lock()
		done = true
		mu.Unlock()
		cancel()
	}
}
