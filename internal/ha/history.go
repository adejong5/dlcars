package ha

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"
)

// Point is one recorded state of an entity: the state, from T until the next
// point.
type Point struct {
	T time.Time
	S string
}

// Stat is one period of Home Assistant's long-term statistics, starting at T.
// A summary the sensor doesn't keep is NaN.
type Stat struct {
	T                                  time.Time
	Mean, Min, Max, Sum, State, Change float64
}

// Value returns the summary named by a statistics type (mean, min, max, sum,
// state, change).
func (s Stat) Value(typ string) float64 {
	switch typ {
	case "min":
		return s.Min
	case "max":
		return s.Max
	case "sum":
		return s.Sum
	case "state":
		return s.State
	case "change":
		return s.Change
	}
	return s.Mean
}

// Historian reads Home Assistant's recorder: what entities did over a window
// of time. The live client and the mock both implement it.
type Historian interface {
	// History returns an entity's states (or, when attribute is set, that
	// attribute's values) from start to end, oldest first, beginning with the
	// one it had at start.
	History(ctx context.Context, id, attribute string, start, end time.Time) ([]Point, error)
	// Statistics returns an entity's long-term statistics for each period
	// (5minute, hour, day, week, month) from start to end, oldest first.
	Statistics(ctx context.Context, id string, start, end time.Time, period string) ([]Stat, error)
	// Location is Home Assistant's time zone, which charts label times in.
	Location() *time.Location
}

// History reads an entity's recorded states over the WebSocket. Attributes
// cost a full response (every state with its attributes), so only an
// attribute's history asks for them.
func (c *LiveClient) History(ctx context.Context, id, attribute string, start, end time.Time) ([]Point, error) {
	raw, err := c.request(ctx, map[string]any{
		"type":                     "history/history_during_period",
		"start_time":               start.UTC().Format(time.RFC3339Nano),
		"end_time":                 end.UTC().Format(time.RFC3339Nano),
		"entity_ids":               []string{id},
		"minimal_response":         attribute == "",
		"no_attributes":            attribute == "",
		"significant_changes_only": false,
		"include_start_time_state": true,
	})
	if err != nil {
		return nil, err
	}
	return decodeHistory(raw, id, attribute)
}

// decodeHistory reads HA's compressed history format: {"id": [{"s": state,
// "a": attributes, "lu": updated, "lc": changed}, …]}, times in epoch
// seconds; "lc" is only written when it differs from "lu", and is when the
// state began. With an attribute, each point is that attribute's value
// (empty when missing), and only changes are kept.
func decodeHistory(raw json.RawMessage, id, attribute string) ([]Point, error) {
	var res map[string][]struct {
		S  string                     `json:"s"`
		A  map[string]json.RawMessage `json:"a"`
		LU float64                    `json:"lu"`
		LC float64                    `json:"lc"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("ha: decode history: %w", err)
	}
	var ps []Point
	for _, r := range res[id] {
		t := r.LU
		if r.LC > 0 && attribute == "" {
			t = r.LC
		}
		s := r.S
		if attribute != "" {
			s = attrText(r.A[attribute])
			if n := len(ps); n > 0 && ps[n-1].S == s {
				continue
			}
		}
		ps = append(ps, Point{T: epoch(t), S: s})
	}
	return ps, nil
}

// attrText is an attribute value as a state string: a string as it is, a
// number or boolean as JSON writes it, anything else empty.
func attrText(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return string(raw)
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		return string(raw)
	}
	return ""
}

// Statistics reads an entity's long-term statistics over the WebSocket.
func (c *LiveClient) Statistics(ctx context.Context, id string, start, end time.Time, period string) ([]Stat, error) {
	raw, err := c.request(ctx, map[string]any{
		"type":          "recorder/statistics_during_period",
		"start_time":    start.UTC().Format(time.RFC3339Nano),
		"end_time":      end.UTC().Format(time.RFC3339Nano),
		"statistic_ids": []string{id},
		"period":        period,
		"types":         []string{"mean", "min", "max", "sum", "state", "change"},
	})
	if err != nil {
		return nil, err
	}
	return decodeStatistics(raw, id)
}

// decodeStatistics reads {"id": [{"start": …, "mean": …, …}, …]}; start is
// epoch milliseconds (or, from older Home Assistant, an ISO time).
func decodeStatistics(raw json.RawMessage, id string) ([]Stat, error) {
	var res map[string][]map[string]json.RawMessage
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("ha: decode statistics: %w", err)
	}
	var out []Stat
	for _, r := range res[id] {
		t, ok := statTime(r["start"])
		if !ok {
			continue
		}
		out = append(out, Stat{T: t, Mean: statNum(r["mean"]), Min: statNum(r["min"]), Max: statNum(r["max"]),
			Sum: statNum(r["sum"]), State: statNum(r["state"]), Change: statNum(r["change"])})
	}
	return out, nil
}

func statTime(raw json.RawMessage) (time.Time, bool) {
	var ms float64
	if json.Unmarshal(raw, &ms) == nil && ms > 0 {
		return time.UnixMilli(int64(ms)), true
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func statNum(raw json.RawMessage) float64 {
	var f *float64
	if len(raw) == 0 || json.Unmarshal(raw, &f) != nil || f == nil {
		return nan
	}
	return *f
}

var nan = math.NaN()

func epoch(sec float64) time.Time {
	return time.Unix(0, int64(sec*1e9))
}

// Location is Home Assistant's time zone (from get_config), or the server's
// until Home Assistant has said.
func (c *LiveClient) Location() *time.Location {
	if l := c.loc.Load(); l != nil {
		return l
	}
	return time.Local
}

// Home is Home Assistant's home location (get_config's latitude and
// longitude); ok is false until Home Assistant has said.
func (c *LiveClient) Home() (lat, lon float64, ok bool) {
	if h := c.home.Load(); h != nil {
		return h[0], h[1], true
	}
	return 0, 0, false
}

// setTimeZone reads get_config's result: the time zone, and the home
// location.
func (c *LiveClient) setTimeZone(raw json.RawMessage) {
	var cfg struct {
		TimeZone  string   `json:"time_zone"`
		Latitude  *float64 `json:"latitude"`
		Longitude *float64 `json:"longitude"`
	}
	if json.Unmarshal(raw, &cfg) != nil {
		return
	}
	if cfg.Latitude != nil && cfg.Longitude != nil {
		c.home.Store(&[2]float64{*cfg.Latitude, *cfg.Longitude})
	}
	if cfg.TimeZone == "" {
		return
	}
	loc, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		c.log.Warn("unknown Home Assistant time zone", "zone", cfg.TimeZone, "err", err)
		return
	}
	c.loc.Store(loc)
}
