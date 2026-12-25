package view

import (
	"testing"
	"time"
)

func TestTodayRange(t *testing.T) {
	loc := time.FixedZone("test", -5*3600)
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, loc)
	daily := []any{
		map[string]any{"datetime": "2026-12-16T05:00:00+00:00", "temperature": 68.0, "templow": 51.0},
		map[string]any{"datetime": "2026-12-17T05:00:00+00:00", "temperature": 70.0, "templow": 40.0},
	}
	if lo, hi, ok := TodayRange(daily, "daily", now); !ok || lo != 51 || hi != 68 {
		t.Errorf("daily: %v %v %v", lo, hi, ok)
	}
	hourly := []any{
		map[string]any{"datetime": "2026-12-16T20:00:00+00:00", "temperature": 60.0},
		map[string]any{"datetime": "2026-12-16T22:00:00+00:00", "temperature": 64.0},
		map[string]any{"datetime": "2026-12-17T04:00:00+00:00", "temperature": 49.0}, // 23:00 here
		map[string]any{"datetime": "2026-12-17T06:00:00+00:00", "temperature": 30.0}, // tomorrow here
	}
	if lo, hi, ok := TodayRange(hourly, "hourly", now); !ok || lo != 49 || hi != 64 {
		t.Errorf("hourly: %v %v %v", lo, hi, ok)
	}
	if _, _, ok := TodayRange(daily[1:], "daily", now); ok {
		t.Error("no entry for today: want none")
	}
}

func TestRenderWeather(t *testing.T) {
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC)
	in := WeatherIn{State: "partlycloudy", Known: true, Now: now,
		Attrs:    map[string]any{"temperature": 63.4, "humidity": 82.0, "temperature_unit": "°F"},
		Forecast: []any{map[string]any{"datetime": "2026-12-16T00:00:00Z", "temperature": 68.0, "templow": 58.0}}, ForecastKind: "daily",
		HasAlert: true, AlertState: "on", AlertKnown: true, SeverityAttr: "severity", TitleAttr: "event",
		AlertAttrs: map[string]any{"severity": "Severe", "event": "Wind Advisory"}}
	w := RenderWeather(in)
	if w.Word != "Partly cloudy" || w.Sky.Glyph != "partly" || w.Sky.Cover != 0.5 {
		t.Errorf("condition: %q %+v", w.Word, w.Sky)
	}
	if w.Temp.Value != "63" || w.Temp.Unit != "°F" || w.Humidity.Value != "82" {
		t.Errorf("readouts: %+v %+v", w.Temp, w.Humidity)
	}
	if w.Low != "58" || w.High != "68" || !w.HasMark || w.Mark < 0.53 || w.Mark > 0.55 {
		t.Errorf("range: %s %s %v %v", w.Low, w.High, w.HasMark, w.Mark)
	}
	if w.Alert.Level != 3 || w.Alert.Word != "severe" || w.Alert.Title != "Wind Advisory" {
		t.Errorf("alert: %+v", w.Alert)
	}

	quietIn := in
	quietIn.AlertState = "off"
	if a := RenderWeather(quietIn).Alert; a.Level != 0 {
		t.Errorf("off: %+v", a)
	}
	gone := WeatherIn{State: "unavailable", Known: true, Now: now}
	w = RenderWeather(gone)
	if w.Word != Placeholder || w.Temp.Value != Placeholder || w.Low != Placeholder || w.Alert.Level != 0 {
		t.Errorf("unavailable: %+v", w)
	}
}

func TestAlertLevels(t *testing.T) {
	for _, tc := range []struct {
		state, sev string
		want       int
	}{
		{"Extreme", "", 4},
		{"2; yellow; Moderate", "", 2},
		{"on", "", 2}, // an alert that names no level
		{"3", "", 2},  // a count of alerts
		{"none", "", 0},
		{"unavailable", "", 0},
		{"on", "Minor", 1},
		{"on", "Orange", 3},
	} {
		in := WeatherIn{HasAlert: true, AlertState: tc.state, AlertKnown: true}
		if tc.sev != "" {
			in.SeverityAttr, in.AlertAttrs = "severity", map[string]any{"severity": tc.sev}
		}
		if got := alertOf(in).Level; got != tc.want {
			t.Errorf("%q/%q: level %d, want %d", tc.state, tc.sev, got, tc.want)
		}
	}
}

func TestAlertAttributePath(t *testing.T) {
	attrs := map[string]any{
		"Alerts": []any{
			map[string]any{"Event": "Wind Advisory", "Severity": "Moderate"},
			map[string]any{"Event": "Winter Storm Watch", "Severity": "Severe"},
		},
		"a.b": "whole name",
	}
	in := WeatherIn{HasAlert: true, AlertState: "2", AlertKnown: true, AlertAttrs: attrs,
		SeverityAttr: "Alerts.1.Severity", TitleAttr: "Alerts.1.Event"}
	if a := alertOf(in); a.Level != 3 || a.Title != "Winter Storm Watch" {
		t.Errorf("path: %+v", a)
	}
	for path, want := range map[string]any{
		"a.b":            "whole name",
		"Alerts.0.Event": "Wind Advisory",
		"Alerts.2.Event": nil,
		"Alerts.x.Event": nil,
		"Alerts.-1":      nil,
		"Missing.0":      nil,
		"a.b.c":          nil,
	} {
		if got := attrAt(attrs, path); got != want {
			t.Errorf("attrAt(%q) = %v, want %v", path, got, want)
		}
	}
}
