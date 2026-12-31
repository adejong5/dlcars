package site

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func weatherPage(settings string) string {
	return "pages:\n  - path: a\n    title: A\n    columns:\n      - - type: weather\n" + settings
}

func TestWeatherSection(t *testing.T) {
	s, err := Parse("test.yaml", []byte(weatherPage(`          heading: Atmosphere
          entity: weather.demo_home
          alert: { entity: binary_sensor.demo_alert, severity_attribute: severity, title_attribute: event }
`)))
	if err != nil {
		t.Fatal(err)
	}
	sec := s.Pages[0].Cols[0][0]
	w := sec.Weather
	if sec.Kind != KindWeather || sec.Heading != "Atmosphere" || w == nil || w.Entity != "weather.demo_home" || w.Condition != "both" || w.Layout != "scan" || !w.Animate || w.Clouds != "live" || w.Where {
		t.Fatalf("section %+v weather %+v", sec, w)
	}
	if !slices.Equal(w.Show, WeatherParts) {
		t.Errorf("show %v, want every part", w.Show)
	}
	if a := w.Alert; a == nil || a.Entity != "binary_sensor.demo_alert" || a.Severity != "severity" || a.TitleAttr != "event" {
		t.Errorf("alert %+v", a)
	}
	if got := s.WeatherEntities(); !slices.Equal(got, []string{"weather.demo_home"}) {
		t.Errorf("weather entities %v", got)
	}

	// no alert: not shown; show in its own order; a place of its own
	s, err = Parse("test.yaml", []byte(weatherPage(`          entity: weather.demo_home
          show: [condition, temperature]
          condition: icon
          layout: profile
          height: 320
          animate: false
          clouds: conditions
          latitude: 51.48
          longitude: 0
`)))
	if err != nil {
		t.Fatal(err)
	}
	w = s.Pages[0].Cols[0][0].Weather
	if !slices.Equal(w.Show, []string{"temperature", "condition"}) || w.Condition != "icon" || w.Layout != "profile" || w.Height != "320px" || w.Animate || w.Clouds != "conditions" || !w.Where || w.Lat != 51.48 {
		t.Errorf("weather %+v", w)
	}
	// 320px in the page's one column, beside its gauges
	if want := 320 / (ColumnsWidth(DefaultScreen, nil) - ColumnGap(DefaultScreen) - profileGauges*rootFont(DefaultScreen)); math.Abs(w.Aspect-want) > 1e-9 {
		t.Errorf("aspect %g, want %g", w.Aspect, want)
	}
	s, _ = Parse("test.yaml", []byte(weatherPage("          entity: weather.demo_home\n          layout: profile\n          height: 30vh\n")))
	if w, want := s.Pages[0].Cols[0][0].Weather, 0.3*float64(DefaultScreen.H)/(ColumnsWidth(DefaultScreen, nil)-ColumnGap(DefaultScreen)-profileGauges*rootFont(DefaultScreen)); w.Height != "30vh" || math.Abs(w.Aspect-want) > 1e-9 {
		t.Errorf("a height in vh: %+v, want aspect %g", w, want)
	}
	s, _ = Parse("test.yaml", []byte(weatherPage("          entity: weather.demo_home\n")))
	if w := s.Pages[0].Cols[0][0].Weather; slices.Contains(w.Show, "alert") {
		t.Errorf("no alert, but show %v", w.Show)
	}
}

func TestWeatherProblems(t *testing.T) {
	cases := []struct{ name, settings, want string }{
		{"no entity", "          show: [temperature]\n", "test.yaml:5: a weather section needs an entity"},
		{"not weather", "          entity: sensor.outside\n", `test.yaml:6: a weather section's entity is a weather entity, like weather.home (got "sensor.outside")`},
		{"layout", "          entity: weather.x\n          layout: compcat\n", `test.yaml:7: layout "compcat": use scan, compact, profile, frame (did you mean "compact"?)`},
		{"part", "          entity: weather.x\n          show: [temprature]\n", `test.yaml:7: show "temprature": use temperature, humidity, high_low, condition, alert (did you mean "temperature"?)`},
		{"height", "          entity: weather.x\n          layout: profile\n          height: tall\n", "test.yaml:8: height: write a number of pixels, or a length in px, rem, em or vh, like 320 or 16rem"},
		{"height's layout", "          entity: weather.x\n          height: 320\n", "test.yaml:7: height is the profile layout's picture's: it needs layout: profile"},
		{"condition", "          entity: weather.x\n          condition: words\n", `test.yaml:7: condition "words": use both, icon, word (did you mean "word"?)`},
		{"clouds", "          entity: weather.x\n          clouds: lvie\n", `test.yaml:7: clouds "lvie": use live, conditions (did you mean "live"?)`},
		{"alert part", "          entity: weather.x\n          show: [alert]\n", "test.yaml:7: show lists alert: give the section an alert"},
		{"alert entity", "          entity: weather.x\n          alert: { severity_attribute: severity }\n", "test.yaml:7: a weather alert needs an entity"},
		{"alert path", "          entity: weather.x\n          alert: { entity: sensor.a, title_attribute: Alerts..Event }\n", "title_attribute is an attribute, or a path into one"},
		{"alert key", "          entity: weather.x\n          alert: { entity: sensor.a, level: x }\n", `unknown setting "level" in a weather section's alert`},
		{"half a place", "          entity: weather.x\n          latitude: 40\n", "test.yaml:5: give latitude and longitude together"},
		{"latitude", "          entity: weather.x\n          latitude: 140\n          longitude: 0\n", "test.yaml:7: latitude is -90 to 90 degrees"},
		{"items", "          entity: weather.x\n          items: []\n", `unknown setting "items" in a weather section`},
	}
	for _, c := range cases {
		_, err := Parse("test.yaml", []byte(weatherPage(c.settings)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v\nwant %q", c.name, err, c.want)
		}
	}
}

func TestWeatherCheck(t *testing.T) {
	s, err := Parse("test.yaml", []byte(weatherPage("          entity: weather.hom\n          alert: { entity: sensor.alerts }\n")))
	if err != nil {
		t.Fatal(err)
	}
	ps := CheckEntities(s, map[string]string{"weather.home": "sunny"})
	if len(ps) != 2 || !strings.Contains(ps[0].Msg, "weather entity weather.hom is not in Home Assistant (did you mean weather.home?)") ||
		!strings.Contains(ps[1].Msg, "weather alert entity sensor.alerts is not in Home Assistant") {
		t.Errorf("%+v", ps)
	}
}
