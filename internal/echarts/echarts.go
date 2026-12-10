// Package echarts draws charts as SVG with Apache ECharts and LCARdS's chart
// option builders, which charts.js bundles (tools/lcardscharts builds it),
// run in QuickJS, a JavaScript engine written in Go. A chart is described
// the way LCARdS's chart card is configured, so Duotronic LCARS draws what LCARdS
// draws.
package echarts

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/adejong5/dlcars/internal/jsvm"
	"modernc.org/quickjs"
)

//go:embed charts.js
var script string

// Request is a chart to draw: an lcards-chart card config, the readings
// behind it and the box it fills.
type Request struct {
	Config   map[string]any               `json:"config"`
	States   map[string]State             `json:"states"`    // the entities' current states
	Rows     []any                        `json:"rows"`      // per source: []Row, []StatRow, or nil when unread
	BandRows []any                        `json:"band_rows"` // per state band: []Row
	Words    map[string]map[string]string `json:"words,omitempty"`
	Now      int64                        `json:"now"` // ms since the epoch
	Width    int                          `json:"width"`
	Height   int                          `json:"height"`
	TimeZone string                       `json:"time_zone"`
	Language string                       `json:"language"`
	Vars     map[string]string            `json:"vars"`   // CSS variables, for colors
	Tokens   map[string]any               `json:"tokens"` // LCARdS theme tokens the chart's defaults read
}

// State is an entity's state as Home Assistant reports it.
type State struct {
	State      string         `json:"state"`
	Attributes map[string]any `json:"attributes"`
}

// Row is a state in an entity's history, as Home Assistant's history stream
// sends it.
type Row struct {
	S  string         `json:"s"`
	A  map[string]any `json:"a,omitempty"`
	LU float64        `json:"lu"` // seconds since the epoch
}

// StatRow is a long-term statistics period.
type StatRow struct {
	Start  int64    `json:"start"` // ms since the epoch
	Mean   *float64 `json:"mean,omitempty"`
	Min    *float64 `json:"min,omitempty"`
	Max    *float64 `json:"max,omitempty"`
	Sum    *float64 `json:"sum,omitempty"`
	State  *float64 `json:"state,omitempty"`
	Change *float64 `json:"change,omitempty"`
}

// Engine draws charts on a few JavaScript engines (internal/jsvm), each
// with the bundle loaded. One engine draws one chart at a time.
type Engine struct {
	pool *jsvm.Pool
}

// memory is the most a chart engine may allocate: a chart takes about a
// kilobyte per point it draws, so this holds two series of 100,000 points
// with room to spare, and a chart past it shows NO DATA instead of taking
// the server's memory.
const memory = 512 << 20

// New returns an engine that runs up to n charts at once.
func New(n int) *Engine {
	return &Engine{pool: jsvm.New("echarts", script, n, 20*time.Second, memory)}
}

// Render draws a chart and returns its SVG document. Its ids start with
// idPrefix, so several charts can share a page, and its references to them
// (url(#id)) go through page, the page's URL relative to the document's
// base, since the page's <base href> would otherwise send them elsewhere.
// It waits for an engine only while ctx lasts.
func (e *Engine) Render(ctx context.Context, req Request, idPrefix, page string) (string, error) {
	in, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	var out string
	if err := e.pool.DoContext(ctx, func(vm *quickjs.VM) (err error) {
		out, err = call(vm, string(in))
		return err
	}); err != nil {
		return "", err
	}
	return fixIDs(out, idPrefix, page), nil
}

// call runs the bundle's dlcarsChart.
func call(vm *quickjs.VM, in string) (string, error) {
	v, err := vm.Call("dlcarsChart", in)
	if err != nil {
		return "", fmt.Errorf("echarts: %w", err)
	}
	s, ok := v.(string)
	if !ok {
		return "", errors.New("echarts: no SVG")
	}
	return s, nil
}

// Close stops the engines not in use.
func (e *Engine) Close() { e.pool.Close() }

// ZRender names its ids zr<instance>-…; each chart's own prefix keeps them
// apart on a page.
var zrID = regexp.MustCompile(`\bzr\d+-`)

func fixIDs(svg, idPrefix, page string) string {
	svg = zrID.ReplaceAllLiteralString(svg, idPrefix+"-")
	return strings.ReplaceAll(svg, "url(#", "url("+page+"#")
}
