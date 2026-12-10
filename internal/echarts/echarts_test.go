package echarts

import (
	"context"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"modernc.org/quickjs"
)

var now = time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)

func request(config map[string]any, rows ...any) Request {
	return Request{
		Config: config,
		States: map[string]State{
			"sensor.t": {State: "21.3", Attributes: map[string]any{"friendly_name": "Hall", "unit_of_measurement": "°C"}},
			"sensor.h": {State: "50", Attributes: map[string]any{"friendly_name": "Humidity", "unit_of_measurement": "%"}},
		},
		Rows: rows, Now: now.UnixMilli(), Width: 600, Height: 200, TimeZone: "America/Toronto", Language: "en",
		Vars: map[string]string{"--chart-1-color": "#ff9900", "--chart-2-color": "#99ccff", "--chart-grid-color": "#666688", "--chart-axis-color": "#d3d3d3"},
		Tokens: map[string]any{
			"components.chart.colors":    []string{"var(--chart-1-color)", "var(--chart-2-color)"},
			"components.chart.gridColor": "var(--chart-grid-color)",
			"components.chart.axisColor": "var(--chart-axis-color)",
		},
	}
}

func day(f func(i int) float64) []Row {
	var rows []Row
	for i := range 288 {
		t := now.Add(-time.Duration(287-i) * 5 * time.Minute)
		rows = append(rows, Row{S: strconv.FormatFloat(f(i), 'f', 1, 64), LU: float64(t.Unix())})
	}
	return rows
}

func current(s string) []Row { return []Row{{S: s, LU: float64(now.Unix())}} }

// The bundle draws LCARdS's charts: a day of two series as areas, gauges
// with their total, a donut; their colors come from the CSS variables.
func TestRender(t *testing.T) {
	e := New(1)
	defer e.Close()
	two := []any{map[string]any{"entity": "sensor.t"}, map[string]any{"entity": "sensor.h"}}
	cases := []struct {
		name string
		req  Request
		want []string
	}{
		{"area", request(map[string]any{"chart_type": "area", "graph_span": "24h", "sources": two},
			day(func(i int) float64 { return 20 + 3*math.Sin(float64(i)/30) }), day(func(i int) float64 { return 45 + 10*math.Cos(float64(i)/20) })),
			[]string{`stroke="#ff9900"`, `stroke="#99ccff"`, ">Hall<", ">Humidity<", "url(systems#c0-"}},
		{"gauge", request(map[string]any{"chart_type": "radialBar", "sources": two, "style": map[string]any{"gauge": map[string]any{"total": true}}}, current("21.3"), current("50")),
			[]string{`fill="#ff9900"`, "TOTAL", "Hall: 21.3 °C"}},
		{"donut", request(map[string]any{"chart_type": "donut", "sources": two}, current("21.3"), current("50")),
			[]string{"<path", ">Humidity<"}},
	}
	for _, c := range cases {
		start := time.Now()
		svg, err := e.Render(context.Background(), c.req, "c0", "systems")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		t.Logf("%s: %d bytes in %v", c.name, len(svg), time.Since(start))
		if dir := os.Getenv("ECHARTS_OUT"); dir != "" {
			os.WriteFile(dir+"/"+c.name+".svg", []byte(svg), 0o644)
		}
		for _, w := range c.want {
			if !strings.Contains(svg, w) {
				t.Errorf("%s: no %q", c.name, w)
			}
		}
		if strings.Contains(svg, "url(#") || strings.Contains(svg, `id="zr`) {
			t.Errorf("%s: ids not made the chart's own", c.name)
		}
	}
}

// A chart the bundle can't draw is an error, and the engine draws the next.
func TestRenderError(t *testing.T) {
	e := New(1)
	defer e.Close()
	if err := e.pool.Do(func(vm *quickjs.VM) error { _, err := call(vm, "{not json"); return err }); err == nil {
		t.Error("no error for a broken request")
	}
	if _, err := e.Render(context.Background(), request(map[string]any{"chart_type": "pie", "sources": []any{map[string]any{"entity": "sensor.t"}}}, current("3")), "c", "p"); err != nil {
		t.Errorf("after an error: %v", err)
	}
}
