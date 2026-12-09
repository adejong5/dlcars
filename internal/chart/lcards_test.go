package chart

import (
	"encoding/json"
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }

func config(t *testing.T, sp Spec) string {
	t.Helper()
	b, err := json.Marshal(sp.LCARdS())
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A chart section becomes LCARdS's chart card config: its names, durations
// in milliseconds, units without the space Duotronic LCARS writes, and only what the
// site file sets.
func TestLCARdS(t *testing.T) {
	two := 2
	sp := Spec{Type: Line, Span: 6 * time.Hour, Axes: []Axis{{Min: f(10), Max: f(30)}},
		Thresholds: []Threshold{{Value: 25, Label: "Warm"}, {Value: 12, Color: "var(--blue)", Dash: true}}, ZeroLine: true,
		Series: []Series{
			{Entity: "sensor.hall", Label: "Hall", Unit: " °C", Decimals: &two, Curve: "stepline", Group: &Group{Func: "max", Duration: 30 * time.Minute, Fill: "last"}},
			{Entity: "sensor.energy", Type: Column, Opacity: f(0.4), Stats: &Stats{Type: "change", Period: "day"}},
		},
		Bands: []Band{{Entity: "climate.hall", Attribute: "hvac_action", States: []string{"heating"}, MinDuration: time.Minute, Colors: map[string]string{"heating": "#f80"}, Label: true}},
	}
	want := `{"chart_type":"line","graph_span":21600000,` +
		`"sources":[{"curve":"stepline","entity":"sensor.hall","float_precision":2,"group_by":{"duration":1800000,"fill":"last","func":"max"},"name":"Hall","unit":"°C"},` +
		`{"entity":"sensor.energy","opacity":0.4,"statistics":{"period":"day","type":"change"},"type":"column"}],` +
		`"state_bands":[{"attribute":"hvac_action","color":{"heating":"#f80"},"entity":"climate.hall","label":true,"min_duration":60000,"states":["heating"]}],` +
		`"style":{"thresholds":[{"label":"Warm","value":25},{"color":"var(--blue)","dash":true,"value":12}],"zero_line":true},` +
		`"yaxis":[{"id":"y","max":30,"min":10}]}`
	if got := config(t, sp); got != want {
		t.Errorf("line:\n got %s\nwant %s", got, want)
	}

	// No range: no axis list. Named axes pass as they are.
	if got := config(t, Spec{Type: Area, Span: time.Hour, Axes: []Axis{{}}, Series: []Series{{Entity: "sensor.a"}}}); got != `{"chart_type":"area","graph_span":3600000,"sources":[{"entity":"sensor.a"}]}` {
		t.Errorf("area: %s", got)
	}
	axes := Spec{Type: Line, Span: time.Hour, Axes: []Axis{{ID: "t"}, {ID: "h", Opposite: true, Hidden: true, Max: f(100)}},
		Series: []Series{{Entity: "sensor.a", AxisID: "h"}}}
	if got := config(t, axes); got != `{"chart_type":"line","graph_span":3600000,"sources":[{"entity":"sensor.a","yaxis_id":"h"}],"yaxis":[{"id":"t"},{"id":"h","max":100,"opposite":true,"show":false}]}` {
		t.Errorf("axes: %s", got)
	}

	// A radialBar's range is its series' own.
	g := Spec{Type: RadialBar, Span: time.Hour, Axes: []Axis{{}}, GaugeMax: f(40), GaugeStart: -135, GaugeEnd: 135, GaugeHollow: 65, GaugePercent: true,
		Legend: new(bool), Series: []Series{{Entity: "sensor.t"}}}
	if got := config(t, g); got != `{"chart_type":"radialBar","graph_span":3600000,"sources":[{"entity":"sensor.t"}],"style":{"echarts_options":{"series":{"max":40,"min":0}},"gauge":{"end_angle":135,"hollow":65,"percent":true,"start_angle":-135,"total":false},"legend":{"show":false}}}` {
		t.Errorf("radialBar: %s", got)
	}
	// A gauge's range is style.gauge's.
	g = Spec{Type: Gauge, Span: time.Hour, Axes: []Axis{{}}, GaugeMin: f(-20), GaugeStart: -135, GaugeEnd: 135, Series: []Series{{Entity: "sensor.t"}}}
	if got := config(t, g); got != `{"chart_type":"gauge","graph_span":3600000,"sources":[{"entity":"sensor.t"}],"style":{"gauge":{"end_angle":135,"max":100,"min":-20,"start_angle":-135}}}` {
		t.Errorf("gauge: %s", got)
	}
	r := Spec{Type: Radar, Span: time.Hour, Axes: []Axis{{}}, RadarMax: f(10), Series: []Series{{Entity: "sensor.a"}, {Entity: "sensor.b"}}}
	if got := config(t, r); got != `{"chart_type":"radar","graph_span":3600000,"sources":[{"entity":"sensor.a"},{"entity":"sensor.b"}],"style":{"radar":{"max":10}}}` {
		t.Errorf("radar: %s", got)
	}
	tl := Spec{Type: RangeBar, Span: time.Hour, Series: []Series{{Entity: "light.a", MinDuration: 30 * time.Second, Draw: []string{"on"}, States: map[string]string{"on": "LIT"}}}}
	if got := config(t, tl); got != `{"chart_type":"rangeBar","graph_span":3600000,"sources":[{"entity":"light.a","min_duration":30000,"states":["on"]}]}` {
		t.Errorf("rangeBar: %s", got)
	}
	sk := Spec{Type: Sankey, Span: time.Hour, Series: []Series{{Entity: "sensor.a", Feeds: "Total"}, {Entity: "sensor.b", PartOf: "Kitchen"}, {Entity: "sensor.c", Path: []string{"Up"}}}}
	if got := config(t, sk); got != `{"chart_type":"sankey","graph_span":3600000,"sources":[{"entity":"sensor.a","feeds":"Total"},{"entity":"sensor.b","part_of":"Kitchen"},{"entity":"sensor.c","path":["Up"]}]}` {
		t.Errorf("sankey: %s", got)
	}
}
