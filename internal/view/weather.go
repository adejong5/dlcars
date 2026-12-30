package view

import (
	"math"
	"strconv"
	"strings"
	"time"
)

// Weather is a weather section's display: a weather entity's conditions,
// today's high and low from its forecast, and an alert's severity. The
// planet it is drawn over shows the condition as its Sky.
type Weather struct {
	Condition string // the entity's state, e.g. partlycloudy; "" while unknown
	Word      string // the condition in words, or Placeholder
	Sky       Sky
	Temp      Readout // the temperature, its unit the entity's
	Humidity  Readout
	// Low and High are today's, from the forecast, or Placeholder; Mark is
	// where the temperature is between them, 0–1, and HasMark whether it
	// is known.
	Low, High string
	Mark      float64
	HasMark   bool
	Alert     Alert
}

// Sky is what the planet shows of a condition: how much of the sky near
// the place is cloud (Cover, 0–1), how dark the clouds are (Dark, 0–1) and
// a fog's veil (Haze, 0–1). Glyph is the condition's symbol, of
// WeatherGlyphs.
type Sky struct {
	Cover, Dark, Haze float64
	Glyph             string
}

// WeatherGlyphs are the condition symbols the page draws.
var WeatherGlyphs = []string{"sun", "moon", "partly", "cloud", "fog", "rain", "pour", "snow", "sleet", "hail", "bolt", "storm", "wind", "alert"}

// Alert is a weather alert: its level, 0 none to 4 extreme, the level's
// word, and its title, if the entity names it. Missing is true while the
// alert entity is unknown or unavailable: Word is then Placeholder, as
// for any value that is missing.
type Alert struct {
	Level   int
	Word    string
	Title   string
	Missing bool
}

// AlertLevels are the alert levels' words, by Level, as the Common Alerting
// Protocol's severities (which the National Weather Service and
// Meteoalarm send) name them.
var AlertLevels = []string{"none", "minor", "moderate", "severe", "extreme"}

// WeatherIn is what a weather section shows: the weather entity's state
// and attributes, its forecast's entries and kind, and the alert entity's
// state, with the attributes that give its severity and title ("": its
// state, and none). Now is the time in Home Assistant's zone.
type WeatherIn struct {
	State        string
	Known        bool
	Attrs        map[string]any
	Forecast     []any
	ForecastKind string
	HasAlert     bool
	AlertState   string
	AlertKnown   bool
	AlertAttrs   map[string]any
	SeverityAttr string
	TitleAttr    string
	Now          time.Time
}

// RenderWeather builds a weather section's display. Pure.
func RenderWeather(in WeatherIn) Weather {
	w := Weather{Word: Placeholder, Low: Placeholder, High: Placeholder, Sky: SkyOf(""),
		Temp:     Readout{Label: "Temp", Value: Placeholder},
		Humidity: Readout{Label: "Humidity", Value: Placeholder, Unit: "%"}}
	unit, _ := in.Attrs["temperature_unit"].(string)
	w.Temp.Unit = unit
	if in.Known && !unavailable(in.State) {
		w.Condition = in.State
		w.Word = ConditionWord(in.State)
		w.Sky = SkyOf(in.State)
	}
	temp, hasTemp := number(in.Attrs["temperature"])
	if hasTemp {
		w.Temp.Value, w.Temp.OK = whole(temp), true
	}
	if h, ok := number(in.Attrs["humidity"]); ok {
		w.Humidity.Value, w.Humidity.OK = whole(h), true
	}
	if lo, hi, ok := TodayRange(in.Forecast, in.ForecastKind, in.Now); ok {
		w.Low, w.High = whole(lo), whole(hi)
		if hasTemp {
			w.HasMark = true
			if hi > lo {
				w.Mark = math.Max(0, math.Min(1, (temp-lo)/(hi-lo)))
			} else {
				w.Mark = 0.5
			}
		}
	}
	if in.HasAlert {
		w.Alert = alertOf(in)
	}
	return w
}

// whole is a number rounded to a whole one, as the weather card shows it.
func whole(f float64) string {
	return strconv.FormatFloat(math.Round(f)+0, 'f', 0, 64) // +0: no -0
}

// number is an attribute's value as a number: Home Assistant sends numbers,
// and some integrations numbers in strings.
func number(v any) (float64, bool) {
	switch v := v.(type) {
	case float64:
		return v, !math.IsNaN(v) && !math.IsInf(v, 0)
	case int:
		return float64(v), true
	case string:
		return Num(v)
	}
	return 0, false
}

// conditionWords are Home Assistant's weather conditions in words.
var conditionWords = map[string]string{
	"clear-night":     "Clear",
	"cloudy":          "Cloudy",
	"exceptional":     "Exceptional",
	"fog":             "Fog",
	"hail":            "Hail",
	"lightning":       "Lightning",
	"lightning-rainy": "Storms",
	"partlycloudy":    "Partly cloudy",
	"pouring":         "Heavy rain",
	"rainy":           "Rain",
	"snowy":           "Snow",
	"snowy-rainy":     "Sleet",
	"sunny":           "Sunny",
	"windy":           "Windy",
	"windy-variant":   "Windy",
}

// ConditionWord is a weather condition in words: Home Assistant's, or for
// one it doesn't list, the condition with its dashes and underscores as
// spaces.
func ConditionWord(c string) string {
	if w, ok := conditionWords[c]; ok {
		return w
	}
	return strings.NewReplacer("-", " ", "_", " ").Replace(c)
}

// skies are what the planet shows of each of Home Assistant's conditions.
var skies = map[string]Sky{
	"sunny":           {Cover: 0.08, Glyph: "sun"},
	"clear-night":     {Cover: 0.08, Glyph: "moon"},
	"partlycloudy":    {Cover: 0.5, Glyph: "partly"},
	"cloudy":          {Cover: 0.82, Dark: 0.2, Glyph: "cloud"},
	"fog":             {Cover: 0.45, Haze: 0.75, Glyph: "fog"},
	"rainy":           {Cover: 0.82, Dark: 0.45, Glyph: "rain"},
	"pouring":         {Cover: 0.9, Dark: 0.65, Glyph: "pour"},
	"snowy":           {Cover: 0.82, Dark: 0.1, Glyph: "snow"},
	"snowy-rainy":     {Cover: 0.82, Dark: 0.35, Glyph: "sleet"},
	"hail":            {Cover: 0.82, Dark: 0.55, Glyph: "hail"},
	"lightning":       {Cover: 0.8, Dark: 0.7, Glyph: "bolt"},
	"lightning-rainy": {Cover: 0.88, Dark: 0.8, Glyph: "storm"},
	"windy":           {Cover: 0.3, Glyph: "wind"},
	"windy-variant":   {Cover: 0.55, Dark: 0.15, Glyph: "wind"},
	"exceptional":     {Cover: 0.65, Dark: 0.5, Glyph: "alert"},
}

// SkyOf is what the planet shows of a condition; a condition Home
// Assistant doesn't list shows the planet's usual clouds and no symbol.
func SkyOf(c string) Sky {
	if s, ok := skies[c]; ok {
		return s
	}
	return Sky{Cover: 0.38}
}

// TodayRange is today's low and high from a forecast's entries: of a daily
// forecast, today's entry's templow and temperature; of an hourly or
// twice-daily one, the least and most of today's entries. ok is false when
// no entry is for today, now's day in its zone.
func TodayRange(entries []any, kind string, now time.Time) (lo, hi float64, ok bool) {
	y, m, d := now.Date()
	for _, e := range entries {
		em, isMap := e.(map[string]any)
		if !isMap {
			continue
		}
		ds, _ := em["datetime"].(string)
		t, err := time.Parse(time.RFC3339, ds)
		if err != nil {
			continue
		}
		ty, tm, td := t.In(now.Location()).Date()
		if ty != y || tm != m || td != d {
			continue
		}
		high, hasHigh := number(em["temperature"])
		low, hasLow := number(em["templow"])
		if !hasHigh {
			continue
		}
		if !hasLow {
			low = high
		}
		if kind == "daily" {
			return math.Min(low, high), math.Max(low, high), true
		}
		if !ok {
			lo, hi, ok = math.Min(low, high), math.Max(low, high), true
		} else {
			lo, hi = math.Min(lo, math.Min(low, high)), math.Max(hi, math.Max(low, high))
		}
	}
	return lo, hi, ok
}

// quiet are an alert entity's states that mean no alert.
var quiet = map[string]bool{"": true, "off": true, "none": true, "0": true, "false": true, "clear": true, "ok": true, "no": true}

// alertWords are the words that give an alert's level, after its
// severities' own: Meteoalarm's awareness colors.
var alertWords = []struct {
	word  string
	level int
}{
	{"extreme", 4}, {"severe", 3}, {"moderate", 2}, {"minor", 1},
	{"red", 4}, {"orange", 3}, {"yellow", 2}, {"green", 1},
}

// alertOf is the alert the alert entity shows: missing while the entity
// is absent, unknown or unavailable; none while its state is quiet; else
// its level from its severity (its state, or the severity attribute),
// moderate for a severity that names none, as an alert of a level the
// entity doesn't say.
func alertOf(in WeatherIn) Alert {
	st := strings.ToLower(strings.TrimSpace(in.AlertState))
	if !in.AlertKnown || st == "unknown" || st == "unavailable" {
		return Alert{Word: Placeholder, Missing: true}
	}
	if quiet[st] {
		return Alert{Word: "No alerts"}
	}
	sev := st
	if in.SeverityAttr != "" {
		sev = strings.ToLower(attrText(attrAt(in.AlertAttrs, in.SeverityAttr)))
	}
	a := Alert{Level: 2}
	for _, w := range alertWords {
		if strings.Contains(sev, w.word) {
			a.Level = w.level
			break
		}
	}
	a.Word = AlertLevels[a.Level]
	if in.TitleAttr != "" {
		a.Title = attrText(attrAt(in.AlertAttrs, in.TitleAttr))
	}
	return a
}

// attrAt is the attribute named name, or the value at a path into one:
// segments separated by ".", a name reading an object's key and a number a
// list's item from 0 (Alerts.0.Event). An attribute named the whole path is
// read first. A path that leads nowhere is nil.
func attrAt(attrs map[string]any, name string) any {
	if v, ok := attrs[name]; ok {
		return v
	}
	var v any = attrs
	for _, seg := range strings.Split(name, ".") {
		switch c := v.(type) {
		case map[string]any:
			v = c[seg]
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(c) {
				return nil
			}
			v = c[i]
		default:
			return nil
		}
	}
	return v
}

// attrText is an attribute's value as text: a string, a number, or a list's
// first item.
func attrText(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		if len(v) > 0 {
			return attrText(v[0])
		}
	}
	return ""
}
