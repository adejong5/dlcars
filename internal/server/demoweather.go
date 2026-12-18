package server

import (
	"net/http"
	"time"

	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/view"
)

// demoWeather is a weather section of the components page: made-up
// weather, not an entity's, at a made-up place.
type demoWeather struct {
	ID      string
	Weather *site.Weather
	cond    string
	temp    float64
	hum     float64
	lo, hi  float64
	alert   string // its severity, or "" for none
	event   string
}

// demoWeathers are the components page's weather sections: each layout,
// moving, the frame's in a storm.
var demoWeathers = func() []demoWeather {
	wx := func(layout string) *site.Weather {
		return &site.Weather{Entity: "weather.demo", Condition: "both", Layout: layout, Animate: true,
			Show: site.WeatherParts, Alert: &site.WeatherAlert{Entity: "sensor.demo_weather_alert", Severity: "severity", TitleAttr: "event"},
			Lat: 37.8, Lon: -122.4, Where: true}
	}
	return []demoWeather{
		{"demo-wx-scan", wx("scan"), "partlycloudy", 59, 68, 50, 61, "", ""},
		{"demo-wx-compact", wx("compact"), "windy", 57, 58, 50, 60, "minor", "Small Craft Advisory"},
		{"demo-wx-profile", wx("profile"), "rainy", 53, 89, 49, 55, "moderate", "Wind Advisory"},
		{"demo-wx-frame", wx("frame"), "lightning-rainy", 51, 96, 48, 54, "severe", "High Wind Warning"},
	}
}()

// demoWeatherIn is a components page weather section's made-up weather,
// and whether w is one.
func demoWeatherIn(w *site.Weather, now time.Time) (view.WeatherIn, bool) {
	for _, d := range demoWeathers {
		if d.Weather != w {
			continue
		}
		in := view.WeatherIn{State: d.cond, Known: true, Now: now, ForecastKind: "daily",
			Attrs:    map[string]any{"temperature": d.temp, "humidity": d.hum, "temperature_unit": "°F"},
			Forecast: []any{map[string]any{"datetime": now.Format(time.RFC3339), "temperature": d.hi, "templow": d.lo}},
			HasAlert: true, SeverityAttr: "severity", TitleAttr: "event", AlertState: "none", AlertKnown: true}
		if d.alert != "" {
			in.AlertState, in.AlertAttrs = "on", map[string]any{"severity": d.alert, "event": d.event}
		}
		return in, true
	}
	return view.WeatherIn{}, false
}

// handleDemoGlobe serves the components page's planets, /_/globe/<file>.
func (s *Server) handleDemoGlobe(w http.ResponseWriter, r *http.Request) {
	s.serveGlobe(w, r, func(id string) *site.Weather {
		for _, d := range demoWeathers {
			if d.ID == id {
				return d.Weather
			}
		}
		return nil
	})
}
