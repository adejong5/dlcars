package ha

import (
	"context"
	"hash/fnv"
	"math"
	"strconv"
	"strings"
	"time"
)

// The mock's history is a function of the entity and the time, so a chart
// drawn again shows the same past: numbers follow a daily swing, a faster
// ripple and some noise inside the entity's display range; on/off entities
// and modes change on a fixed slot grid.

const (
	mockStep       = 5 * time.Minute  // one fabricated reading per step
	mockSlot       = 20 * time.Minute // on/off and modes change at most this often
	mockActionSlot = 90 * time.Minute // what a thermostat is doing changes more slowly
)

// mockActions are what a thermostat is doing (its hvac_action attribute).
var mockActions = []string{"heating", "idle", "cooling", "idle"}

// History fabricates an entity's states, or an attribute's values (an
// hvac_action-like word for *_action attributes, else a number), from start
// to end.
func (m *MockSource) History(_ context.Context, id, attribute string, start, end time.Time) ([]Point, error) {
	if attribute != "" {
		id += "@" + attribute // its own pattern
	}
	states, ok := mockStates[domainOf(id)]
	slot := mockSlot
	if strings.HasSuffix(attribute, "_action") {
		states, ok, slot = mockActions, true, mockActionSlot
	} else if attribute != "" {
		ok = false
	}
	if ok {
		var ps []Point
		for t := start.Truncate(slot); t.Before(end); t = t.Add(slot) {
			s := mockStateAt(id, states, t)
			if len(ps) > 0 && ps[len(ps)-1].S == s {
				continue
			}
			ps = append(ps, Point{T: maxTime(t, start), S: s})
		}
		return ps, nil
	}
	r := m.historyRange(id)
	var ps []Point
	for t := start.Truncate(mockStep); t.Before(end); t = t.Add(mockStep) {
		v := mockValueAt(id, r, t)
		ps = append(ps, Point{T: maxTime(t, start), S: strconv.FormatFloat(roundTo(v, 1), 'f', -1, 64)})
	}
	return ps, nil
}

// Statistics fabricates long-term statistics from the same readings.
func (m *MockSource) Statistics(_ context.Context, id string, start, end time.Time, period string) ([]Stat, error) {
	r := m.historyRange(id)
	var out []Stat
	sum := 0.0
	for t := periodStart(start, period); t.Before(end); t = periodNext(t, period) {
		next := periodNext(t, period)
		n, total := 0, 0.0
		st := Stat{T: t, Min: math.Inf(1), Max: math.Inf(-1)}
		for s := t; s.Before(next); s = s.Add(mockStep) {
			v := mockValueAt(id, r, s)
			n++
			total += v
			st.Min = math.Min(st.Min, v)
			st.Max = math.Max(st.Max, v)
			st.State = v
		}
		st.Mean = total / float64(n)
		st.Change = st.Mean * float64(n) / 100 // a meter running at the mean rate
		sum += st.Change
		st.Sum = sum
		out = append(out, st)
	}
	return out, nil
}

// Location is the server's own time zone.
func (m *MockSource) Location() *time.Location { return time.Local }

// historyRange is the range an entity's history moves in: its display range,
// or 5 to 95.
func (m *MockSource) historyRange(id string) [2]float64 {
	if r, ok := m.rangeOf(id); ok {
		return r
	}
	return [2]float64{5, 95}
}

func mockValueAt(id string, r [2]float64, t time.Time) float64 {
	h := mockHash(id, 0)
	phase := float64(h%1000) / 1000 * 2 * math.Pi
	sec := float64(t.Unix())
	day := math.Sin(2*math.Pi*sec/86400 + phase)
	ripple := math.Sin(2*math.Pi*sec/(3*3600) + 2*phase)
	noise := float64(mockHash(id, t.Unix()/int64(mockStep/time.Second))%1000)/1000*2 - 1
	f := 0.5 + 0.3*day + 0.1*ripple + 0.06*noise // within 0.04 … 0.96
	return r[0] + (r[1]-r[0])*f
}

func mockStateAt(id string, states []string, t time.Time) string {
	h := mockHash(id, t.Unix()/int64(mockSlot/time.Second))
	if len(states) == 2 { // on/off-like: mostly the second state ("off")
		if h%4 == 0 {
			return states[0]
		}
		return states[1]
	}
	return states[h%uint64(len(states))]
}

func mockHash(id string, n int64) uint64 {
	f := fnv.New64a()
	f.Write([]byte(id))
	f.Write([]byte(strconv.FormatInt(n, 10)))
	return f.Sum64()
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// periodStart and periodNext step through statistics periods in local time.
func periodStart(t time.Time, period string) time.Time {
	switch period {
	case "5minute":
		return t.Truncate(5 * time.Minute)
	case "hour":
		return t.Truncate(time.Hour)
	}
	y, mo, d := t.Date()
	day := time.Date(y, mo, d, 0, 0, 0, 0, t.Location())
	switch period {
	case "week":
		return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	case "month":
		return time.Date(y, mo, 1, 0, 0, 0, 0, t.Location())
	}
	return day
}

func periodNext(t time.Time, period string) time.Time {
	switch period {
	case "5minute":
		return t.Add(5 * time.Minute)
	case "hour":
		return t.Add(time.Hour)
	case "week":
		return t.AddDate(0, 0, 7)
	case "month":
		return t.AddDate(0, 1, 0)
	}
	return t.AddDate(0, 0, 1)
}
