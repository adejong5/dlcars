package ha

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"
)

// Home Assistant's compressed history: "lc" (when the state began) is only
// written when it differs from "lu".
func TestDecodeHistory(t *testing.T) {
	raw := json.RawMessage(`{"sensor.demo_temperature":[
		{"s":"20.5","lu":1700000100.5,"lc":1700000000},
		{"s":"21","lu":1700000200},
		{"s":"unavailable","lu":1700000300.25}]}`)
	ps, err := decodeHistory(raw, "sensor.demo_temperature", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 3 || ps[0].S != "20.5" || ps[0].T.Unix() != 1700000000 || ps[1].T.Unix() != 1700000200 || ps[2].S != "unavailable" {
		t.Errorf("points %+v", ps)
	}
	if ps, _ := decodeHistory(json.RawMessage(`{}`), "sensor.none", ""); len(ps) != 0 {
		t.Errorf("an entity with no history: %+v", ps)
	}
}

// An attribute's history keeps only its changes, and reads numbers too.
func TestDecodeAttributeHistory(t *testing.T) {
	raw := json.RawMessage(`{"climate.hall":[
		{"s":"heat","a":{"hvac_action":"idle","current_temperature":20},"lu":1700000000},
		{"s":"heat","a":{"hvac_action":"heating","current_temperature":20},"lu":1700000100},
		{"s":"heat","a":{"hvac_action":"heating","current_temperature":21.5},"lu":1700000200},
		{"s":"off","a":{},"lu":1700000300}]}`)
	ps, _ := decodeHistory(raw, "climate.hall", "hvac_action")
	if len(ps) != 3 || ps[0].S != "idle" || ps[1].S != "heating" || ps[1].T.Unix() != 1700000100 || ps[2].S != "" {
		t.Errorf("hvac_action %+v", ps)
	}
	ps, _ = decodeHistory(raw, "climate.hall", "current_temperature")
	if len(ps) != 3 || ps[0].S != "20" || ps[1].S != "21.5" {
		t.Errorf("current_temperature %+v", ps)
	}
}

func TestDecodeStatistics(t *testing.T) {
	raw := json.RawMessage(`{"sensor.demo_energy":[
		{"start":1700000000000,"end":1700003600000,"change":1.5,"sum":10,"state":110,"mean":null},
		{"start":"2023-11-14T23:13:20+00:00","mean":3,"min":1,"max":5}]}`)
	st, err := decodeStatistics(raw, "sensor.demo_energy")
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 2 || st[0].T.Unix() != 1700000000 || st[0].Change != 1.5 || !math.IsNaN(st[0].Mean) {
		t.Errorf("first period %+v", st)
	}
	if st[1].Value("max") != 5 || st[1].Value("mean") != 3 || !math.IsNaN(st[1].Value("change")) {
		t.Errorf("second period %+v", st[1])
	}
}

func TestSetTimeZone(t *testing.T) {
	c := NewLive("ws://unused", "", slog.New(slog.NewTextHandler(io.Discard, nil)))
	if c.Location() != time.Local {
		t.Error("before get_config the server's zone is used")
	}
	c.setTimeZone(json.RawMessage(`{"time_zone":"Europe/Amsterdam","unit_system":{}}`))
	if c.Location().String() != "Europe/Amsterdam" {
		t.Errorf("zone %v", c.Location())
	}
}

// The mock's past is the same every time it is read, starts at the window's
// start, and stays inside the display range.
func TestMockHistoryIsStable(t *testing.T) {
	m := NewMock()
	m.HintRange("sensor.demo_temperature", 10, 30)
	end := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	start := end.Add(-6 * time.Hour)
	a, _ := m.History(context.Background(), "sensor.demo_temperature", "", start, end)
	b, _ := m.History(context.Background(), "sensor.demo_temperature", "", start, end)
	if len(a) == 0 || len(a) != len(b) || a[10] != b[10] || !a[0].T.Equal(start) {
		t.Fatalf("history not stable: %d vs %d points", len(a), len(b))
	}
	for _, p := range a {
		var v float64
		json.Unmarshal([]byte(p.S), &v)
		if v < 10 || v > 30 {
			t.Fatalf("value %v outside the range", v)
		}
	}
	lights, _ := m.History(context.Background(), "light.bridge", "", start, end)
	for i := 1; i < len(lights); i++ {
		if lights[i].S == lights[i-1].S {
			t.Fatal("an on/off history lists only changes")
		}
	}
	stats, _ := m.Statistics(context.Background(), "sensor.demo_energy", start, end, "hour")
	if len(stats) != 6 || stats[0].Min > stats[0].Mean || stats[0].Mean > stats[0].Max {
		t.Errorf("statistics %+v", stats)
	}
}
