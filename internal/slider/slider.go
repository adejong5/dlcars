// Package slider draws sliders with LCARdS's slider card, which slider.js
// bundles (tools/lcardsslider builds it), run in QuickJS (internal/jsvm). A
// slider is configured as LCARdS's slider card is, so Duotronic LCARS draws what
// LCARdS draws, and the service call that sets its value is LCARdS's too.
// The bundle also recolors theme variables for an LCARdS alert mode
// (AlertVars), and names the sound file an alert plays (AlertSound).
package slider

import (
	"context"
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
	Config map[string]any    `json:"config"`           // without its type
	State  *State            `json:"state"`            // nil when unknown
	States map[string]State  `json:"states,omitempty"` // the other entities it reads, those known: its settings' (site.Slider's States), and its drawings' (Result's Missing)
	Width  int               `json:"width"`            // px
	Height int               `json:"height"`           // px
	Vars   map[string]string `json:"vars"`             // CSS variables, for colors
	ID     string            `json:"id"`               // the drawing's element ids start with it
	Page   string            `json:"page"`             // the page's address, for references to them
	Value  *float64          `json:"value,omitempty"`
	Point  *Point            `json:"point,omitempty"`
	Send   bool              `json:"send,omitempty"` // also work out the service call for the value
}

// State is an entity's state as Home Assistant reports it.
type State struct {
	State      string         `json:"state"`
	Attributes map[string]any `json:"attributes"`
}

// Read is what a drawing read of an entity: its state, some of its
// attributes (sorted), or all of it (its keys were listed).
type Read struct {
	State      bool     `json:"state"`
	Attributes []string `json:"attributes"`
	All        bool     `json:"all"`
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
	// Missing are the entities the card asked for that the request didn't
	// carry, such as one a template builds the id of (states['sensor.' +
	// room]), sorted.
	Missing []string `json:"missing"`
	// Reads are what the drawing read of each entity it was given but
	// its own and looked up: nothing more when it only looked it up.
	Reads    map[string]Read `json:"reads"`
	Errors   []string        `json:"errors"` // LCARdS's findings on the config
	Warnings []string        `json:"warnings"`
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

// memory is the most a slider engine may allocate: about four times what
// drawing needs, so a site file's runaway template ([[[ … ]]]) fails
// instead of taking the server's memory.
const memory = 64 << 20

// New returns an engine that draws up to n sliders at once.
func New(n int) *Engine {
	return &Engine{pool: jsvm.New("slider", script, n, 10*time.Second, memory)}
}

// Close stops the engines not in use.
func (e *Engine) Close() { e.pool.Close() }

// Draw draws a slider, waiting for an engine only while ctx lasts.
func (e *Engine) Draw(ctx context.Context, req Request) (*Result, error) {
	in, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	var out string
	if err := e.pool.DoContext(ctx, func(vm *quickjs.VM) error {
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

// AlertVars recolors CSS variables for an LCARdS alert mode (red_alert …)
// with LCARdS's own alert transform, tuned by the Alert Mode Lab's helpers:
// lab holds the input_number.lcards_alert_lab_* states Home Assistant has,
// by their names less "input_number.lcards_". It returns the variables the
// mode changes, with their new values.
func (e *Engine) AlertVars(vars map[string]string, mode string, lab map[string]string) (map[string]string, error) {
	if lab == nil {
		lab = map[string]string{}
	}
	in, err := json.Marshal(map[string]any{"vars": vars, "mode": mode, "helpers": lab})
	if err != nil {
		return nil, err
	}
	var out string
	if err := e.pool.Do(func(vm *quickjs.VM) error {
		v, err := vm.Call("dlcarsAlertVars", string(in))
		if err != nil {
			return fmt.Errorf("alert colors: %w", err)
		}
		out, _ = v.(string)
		return nil
	}); err != nil {
		return nil, err
	}
	changed := map[string]string{}
	if err := json.Unmarshal([]byte(out), &changed); err != nil {
		return nil, fmt.Errorf("alert colors: %w", err)
	}
	return changed, nil
}

// SoundRequest is what names the file a sound event plays, as LCARdS's
// SoundManager resolves it: the event (alert_red, alert_clear, ...), the
// scheme names to try in turn (a device's or user's, then the helper's),
// the custom schemes (custom_sound_schemes), and the per-event overrides
// of each scope, global, user and device (nil where there are none).
type SoundRequest struct {
	Event     string                    `json:"event"`
	Schemes   []string                  `json:"schemes"`
	Custom    map[string]map[string]any `json:"custom"`
	Overrides [3]map[string]any         `json:"overrides"`
}

// AlertSound is the URL of the file a sound event plays, with LCARdS's
// sound packs: an LCARdS path (/lcards/sounds/...) or the URL a user gave;
// "" for silence. unsupported names a sound only a browser running LCARdS
// plays (one from Home Assistant's media library).
func (e *Engine) AlertSound(req SoundRequest) (url, unsupported string, err error) {
	in, err := json.Marshal(req)
	if err != nil {
		return "", "", err
	}
	var out string
	if err := e.pool.Do(func(vm *quickjs.VM) error {
		v, err := vm.Call("dlcarsAlertSound", string(in))
		if err != nil {
			return fmt.Errorf("alert sound: %w", err)
		}
		out, _ = v.(string)
		return nil
	}); err != nil {
		return "", "", err
	}
	var res struct{ URL, Unsupported string }
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		return "", "", fmt.Errorf("alert sound: %w", err)
	}
	return res.URL, res.Unsupported, nil
}
