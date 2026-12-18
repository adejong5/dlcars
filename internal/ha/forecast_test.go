package ha

import (
	"encoding/json"
	"testing"
)

// A forecast's subscription hears Home Assistant's forecasts and its
// refusal; get_config gives the home location.
func TestForecastMessages(t *testing.T) {
	c := testClient()
	var got []ForecastResult
	sub := &forecastSub{entity: "weather.demo", kind: "daily", report: func(r ForecastResult) { got = append(got, r) }, id: 7}
	c.fcs = map[*forecastSub]bool{sub: true}
	c.fcByID = map[int]*forecastSub{7: sub}
	for _, raw := range []string{
		`{"id":7,"type":"result","success":true,"result":null}`,
		`{"id":7,"type":"event","event":{"type":"daily","forecast":[{"datetime":"2026-12-16T12:00:00+00:00","temperature":68,"templow":51}]}}`,
		`{"id":7,"type":"result","success":false,"error":{"code":"not_supported","message":"no daily"}}`,
	} {
		var m wsMsg
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		c.handle(m)
	}
	if len(got) != 2 || len(got[0].Forecast) != 1 || got[0].Forecast[0]["templow"] != 51.0 || got[1].Error != "not_supported: no daily" {
		t.Errorf("%+v", got)
	}
	c.dropForecastIDs()
	if sub.id != 0 || len(c.fcByID) != 0 {
		t.Error("a dropped connection keeps its subscriptions' ids")
	}

	c.setTimeZone(json.RawMessage(`{"time_zone":"UTC","latitude":52.37,"longitude":4.89}`))
	if lat, lon, ok := c.Home(); !ok || lat != 52.37 || lon != 4.89 {
		t.Errorf("home %v %v %v", lat, lon, ok)
	}
}

func TestMockForecast(t *testing.T) {
	m := NewMock()
	var r ForecastResult
	m.SubscribeForecast("weather.demo", "daily", func(x ForecastResult) { r = x })
	if len(r.Forecast) != 5 || r.Forecast[0]["templow"].(float64) >= r.Forecast[0]["temperature"].(float64) {
		t.Errorf("%+v", r)
	}
	m.SubscribeForecast("weather.demo", "hourly", func(x ForecastResult) { r = x })
	if r.Error == "" {
		t.Error("the mock offers an hourly forecast")
	}
}
