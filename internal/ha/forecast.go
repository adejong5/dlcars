package ha

import (
	"context"
	"encoding/json"
	"math/rand/v2"
	"strconv"
	"time"

	"github.com/coder/websocket/wsjson"
)

// Homer is implemented by sources that know Home Assistant's home
// location, where a weather section's planet is centered.
type Homer interface {
	Home() (lat, lon float64, ok bool)
}

// mockHome is the mock's home: Home Assistant's own default, in its demo.
var mockHome = [2]float64{52.3731339, 4.8903147}

// Home is Home Assistant's default home location.
func (m *MockSource) Home() (lat, lon float64, ok bool) { return mockHome[0], mockHome[1], true }

// ForecastSubscriber is implemented by sources that follow a weather
// entity's forecast. Home Assistant keeps forecasts out of the entity's
// attributes: weather/subscribe_forecast sends one when it subscribes and
// again whenever it changes, and report hears each. kind is daily, hourly
// or twice_daily. cancel ends it; it doesn't wait for the network.
type ForecastSubscriber interface {
	SubscribeForecast(entity, kind string, report func(ForecastResult)) (cancel func())
}

// ForecastResult is a forecast, its entries as Home Assistant sends them
// (datetime, temperature, templow, condition …), or why there is none.
type ForecastResult struct {
	Forecast []map[string]any
	Error    string
}

// ForecastKinds are the forecasts a weather entity may offer, in the order
// they are tried: Home Assistant refuses a kind the entity doesn't offer.
var ForecastKinds = []string{"daily", "twice_daily", "hourly"}

// forecastSub is a forecast the live client follows, across reconnects.
type forecastSub struct {
	entity, kind string
	report       func(ForecastResult)
	id           int // its subscription's id on the connection; 0: none
}

// SubscribeForecast subscribes to an entity's forecast with
// weather/subscribe_forecast, and again after each reconnect.
func (c *LiveClient) SubscribeForecast(entity, kind string, report func(ForecastResult)) func() {
	sub := &forecastSub{entity: entity, kind: kind, report: report}
	c.fcMu.Lock()
	if c.fcs == nil {
		c.fcs = map[*forecastSub]bool{}
		c.fcByID = map[int]*forecastSub{}
	}
	c.fcs[sub] = true
	c.fcMu.Unlock()
	go c.subscribeForecast(sub)
	return func() {
		c.fcMu.Lock()
		delete(c.fcs, sub)
		id := sub.id
		if id != 0 {
			delete(c.fcByID, id)
		}
		c.fcMu.Unlock()
		if id != 0 {
			go func() { _ = c.write(map[string]any{"type": "unsubscribe_events", "subscription": id}) }()
		}
	}
}

// subscribeForecast sends a forecast's subscription, if connected and it
// has none, holding the connection's lock as subscribeTemplate does.
func (c *LiveClient) subscribeForecast(sub *forecastSub) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return
	}
	c.fcMu.Lock()
	if !c.fcs[sub] || sub.id != 0 {
		c.fcMu.Unlock()
		return
	}
	id := int(c.nextID.Add(1))
	sub.id = id
	c.fcByID[id] = sub
	c.fcMu.Unlock()
	cmd := map[string]any{"id": id, "type": "weather/subscribe_forecast", "entity_id": sub.entity, "forecast_type": sub.kind}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := wsjson.Write(ctx, c.conn, cmd); err != nil {
		c.log.Warn("weather/subscribe_forecast", "err", err)
	}
}

// subscribeForecasts sends every forecast's subscription, on a connect.
func (c *LiveClient) subscribeForecasts() {
	c.fcMu.Lock()
	subs := make([]*forecastSub, 0, len(c.fcs))
	for s := range c.fcs {
		subs = append(subs, s)
	}
	c.fcMu.Unlock()
	for _, s := range subs {
		c.subscribeForecast(s)
	}
}

// dropForecastIDs forgets the forecasts' subscriptions, which end with
// their connection.
func (c *LiveClient) dropForecastIDs() {
	c.fcMu.Lock()
	for s := range c.fcs {
		s.id = 0
	}
	clear(c.fcByID)
	c.fcMu.Unlock()
}

// forecastMessage handles a message for a forecast's subscription, and
// reports whether it was one.
func (c *LiveClient) forecastMessage(m wsMsg) bool {
	c.fcMu.Lock()
	sub := c.fcByID[m.ID]
	c.fcMu.Unlock()
	if sub == nil {
		return false
	}
	switch {
	case m.Type == "result" && m.Success != nil && !*m.Success:
		sub.report(ForecastResult{Error: errText(m.Error)})
	case m.Type == "event" && m.Event != nil:
		var fc []map[string]any
		if len(m.Event.Forecast) > 0 && string(m.Event.Forecast) != "null" {
			if err := json.Unmarshal(m.Event.Forecast, &fc); err != nil {
				sub.report(ForecastResult{Error: "forecast: " + err.Error()})
				return true
			}
		}
		sub.report(ForecastResult{Forecast: fc})
	}
	return true
}

// SubscribeForecast reports a daily forecast made up from the entity's
// temperature, the same for an entity all day: today's high above it and
// low below it, then four days more. The mock offers daily forecasts only.
func (m *MockSource) SubscribeForecast(entity, kind string, report func(ForecastResult)) func() {
	if kind != "daily" {
		report(ForecastResult{Error: "not_supported: Weather entity does not support '" + kind + "' forecast"})
		return func() {}
	}
	st, _ := m.State(entity)
	now := time.Now()
	report(ForecastResult{Forecast: mockForecast(entity, st, now)})
	return func() {}
}

// mockForecast is a made-up daily forecast for a weather entity's state at
// now: the same all day.
func mockForecast(entity string, st State, now time.Time) []map[string]any {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	rnd := rand.New(rand.NewPCG(mockHash(entity, -3), uint64(day.Unix())))
	t, ok := st.Attributes["temperature"].(float64)
	if !ok {
		t = 60
	}
	conds := mockStates["weather"]
	var fc []map[string]any
	for i := range 5 {
		hi := roundTo(t+2+8*rnd.Float64()+float64(i)*(rnd.Float64()*4-2), 0)
		lo := roundTo(hi-6-10*rnd.Float64(), 0)
		fc = append(fc, map[string]any{
			"datetime":                  day.AddDate(0, 0, i).Format(time.RFC3339),
			"condition":                 conds[rnd.IntN(len(conds))],
			"temperature":               hi,
			"templow":                   lo,
			"humidity":                  roundTo(40+50*rnd.Float64(), 0),
			"precipitation_probability": strconv.Itoa(rnd.IntN(10) * 10),
		})
	}
	return fc
}
