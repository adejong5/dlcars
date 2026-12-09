// Package slider draws sliders with LCARdS's slider card, which slider.js
// bundles (tools/lcardsslider builds it), run in QuickJS (internal/jsvm). A
// slider is configured as LCARdS's slider card is, so Duotronic LCARS draws what
// LCARdS draws, and the service call that sets its value is LCARdS's too.
package slider

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/adejong5/dlcars/internal/jsvm"
	"modernc.org/quickjs"
)

//go:embed slider.js
var script string

// Request is a slider to draw: an lcards-slider card config, its entity's
// state and the box it fills.
type Request struct {
	Config map[string]any    `json:"config"` // without its type
	State  *State            `json:"state"`  // nil when unknown
	Width  int               `json:"width"`  // px
	Height int               `json:"height"` // px
	Vars   map[string]string `json:"vars"`   // CSS variables, for colours
	ID     string            `json:"id"`     // the drawing's element ids start with it
	Page   string            `json:"page"`   // the page's address, for references to them
	Value  *float64          `json:"value,omitempty"`
	Point  *Point            `json:"point,omitempty"`
	Send   bool              `json:"send,omitempty"` // also work out the service call for the value
}

// State is an entity's state as Home Assistant reports it.
type State struct {
	State      string         `json:"state"`
	Attributes map[string]any `json:"attributes"`
}

// Point is where a vertical slider's or a ring's overlay was touched, as
// fractions of its box from the top left. Prev is the ring's last fraction
// (Result.Fraction) in the same drag, which keeps a drag past an end there.
type Point struct {
	X    float64  `json:"x"`
	Y    float64  `json:"y"`
	Prev *float64 `json:"prev,omitempty"`
}

// Result is a slider's drawing.
type Result struct {
	HTML     string   `json:"html"`     // the card's markup, less its control
	Control  *Control `json:"control"`  // nil when the slider is locked
	Value    float64  `json:"value"`    // the value drawn, in the control's units
	Fraction *float64 `json:"fraction"` // a ring's value as a fraction of its sweep
	Call     *Call    `json:"call"`     // the service call that sets Value, when asked
	Errors   []string `json:"errors"`   // LCARdS's findings on the config
	Warnings []string `json:"warnings"`
}

// Control is where the card's control goes, in pixels from the drawing's
// top left, and its range: a range input ("range"), or an overlay that
// reports where it is touched ("vertical", "ring").
type Control struct {
	Kind   string  `json:"kind"`
	Left   float64 `json:"left"`
	Top    float64 `json:"top"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
	Step   float64 `json:"step"`
	Live   bool    `json:"live"` // values sent while dragging, not only on release (control.live_update)
}

// Call is a Home Assistant service call; its data names the entity.
type Call struct {
	Domain  string         `json:"domain"`
	Service string         `json:"service"`
	Data    map[string]any `json:"data"`
}

// Engine draws sliders on a few JavaScript engines, each with the bundle
// loaded. One engine draws one slider at a time.
type Engine struct {
	pool *jsvm.Pool
}

// New returns an engine that draws up to n sliders at once.
func New(n int) *Engine {
	return &Engine{pool: jsvm.New("slider", script, n, 10*time.Second)}
}

// Close stops the engines not in use.
func (e *Engine) Close() { e.pool.Close() }

// Draw draws a slider.
func (e *Engine) Draw(req Request) (*Result, error) {
	in, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	var out string
	if err := e.pool.Do(func(vm *quickjs.VM) error {
		// the card draws asynchronously: start it, run its jobs, read the result
		if _, err := vm.Call("dlcarsSlider", string(in)); err != nil {
			return fmt.Errorf("slider: %w", err)
		}
		if _, err := vm.ExecutePendingJobs(); err != nil {
			return fmt.Errorf("slider: %w", err)
		}
		v, err := vm.Call("dlcarsSliderResult")
		if err != nil {
			return fmt.Errorf("slider: %w", err)
		}
		out, _ = v.(string)
		if out == "" {
			return errors.New("slider: drawing unfinished")
		}
		return nil
	}); err != nil {
		return nil, err
	}
	var r struct {
		Result
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		return nil, fmt.Errorf("slider: %w", err)
	}
	if r.Error != "" {
		return nil, fmt.Errorf("slider: %s", r.Error)
	}
	return &r.Result, nil
}
