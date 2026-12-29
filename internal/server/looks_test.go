package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/view"
)

// lookSite places one control four ways: on its own settings, without its
// name, with its brightness, and with its state.
const lookSite = `
controls:
  bridge: { name: Bridge, entity: light.bridge }
panels:
  - buttons:
      - { control: bridge, state_content: brightness }
pages:
  - path: a
    title: A
    quick_actions: [bridge, { control: bridge, show_name: false }]
    columns:
      - - type: controls
          groups: [[{ control: bridge, show_state: true }]]
`

// Each place shows the control as it says, in a slot of its look's own, and
// a press sends back the pressed button's look.
func TestButtonLooks(t *testing.T) {
	st, err := site.Parse("t.yaml", []byte(lookSite))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	bridge := map[string]any{"entity_id": "light.bridge"}
	srv.src.CallService("light", "turn_on", map[string]any{"brightness": 153.0}, bridge)
	srv.SetSite("t", "t.yaml", st)
	if ix, _ := srv.siteIndex("t"); len(ix.looks["bridge"]) != 4 {
		t.Fatalf("looks: %+v", ix.looks["bridge"])
	}
	mustContain(t, get(t, srv.Handler(), "/t/a", nil),
		`sse-swap="ctl-bridge-0"><form hx-post="_/action/bridge?look=0"`, `aria-pressed="true">Bridge</button>`,
		`sse-swap="ctl-bridge-1"><form hx-post="_/action/bridge?look=1"`, `aria-pressed="true" aria-label="Bridge" title="Bridge">&nbsp;</button>`,
		`sse-swap="side-bridge-2"`, `>Bridge &middot; 60%</button>`,
		`sse-swap="pill-bridge-3"`, `>Bridge<span class="val">On</span></button>`)

	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, htmxPost("/t/_/action/bridge?s=pill&look=1"))
	mustContain(t, rr.Body.String(), `hx-post="_/action/bridge?s=pill&amp;look=1"`, `aria-pressed="false" aria-label="Bridge" title="Bridge"`)

	// A change outside reaches every look's slots.
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // ": connected"
	srv.src.CallService("light", "turn_on", nil, bridge)
	want := map[string]bool{"ctl-bridge-0": true, "ctl-bridge-1": true, "side-bridge-2": true, "pill-bridge-3": true}
	for len(want) > 0 {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("events not sent: %v", want)
		}
		delete(want, strings.TrimSpace(strings.TrimPrefix(line, "event: ")))
	}
}

// A button's state is On or Off (drawn in capitals), or the attributes state_content names.
func TestStateContent(t *testing.T) {
	st := ha.State{State: "on", Attributes: map[string]any{"brightness": 255.0, "effect": "colorloop", "color_temp_kelvin": 3000.4, "rgb_color": []any{255.0, 128.0, 0.0}}}
	for _, c := range []struct {
		content []string
		on      bool
		want    string
	}{
		{nil, true, "On"},
		{nil, false, "Off"},
		{[]string{"state"}, false, "Off"},
		{[]string{"brightness"}, true, "100%"},
		{[]string{"brightness", "state"}, true, "100% · On"},
		{[]string{"effect", "color_temp_kelvin"}, true, "colorloop · 3000.4"},
		{[]string{"rgb_color"}, true, "255, 128, 0"},
		{[]string{"hs_color"}, false, "Off"}, // none it has
	} {
		if got := stateContent(c.content, st, onoff(c.on)); got != c.want {
			t.Errorf("%v: %q, want %q", c.content, got, c.want)
		}
	}
}

// A control's colors reach every kind of its button, as the theme's
// variables, and a place can set its own.
func TestButtonColors(t *testing.T) {
	st, err := site.Parse("t.yaml", []byte(`
controls:
  floods: { name: Floods, entity: light.bridge, color: red }
  motion: { name: Motion, entity: light.bridge, color: { active: mars, inactive: "#334455" }, text_color: white }
  gone: { name: Gone, entity: light.gone, show_state: true, color: { unavailable: "#111111" } }
panels:
  - buttons:
      - { control: floods, color: { inactive: gray } }
      - { name: Label, text_color: ice }
pages:
  - path: a
    title: A
    quick_actions: [floods, motion, gone]
    columns:
      - - type: controls
          groups: [[{ control: motion, color: sunflower }]]
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.src.CallService("light", "turn_on", nil, map[string]any{"entity_id": "light.bridge"})
	srv.SetSite("t", "t.yaml", st)
	mustContain(t, get(t, srv.Handler(), "/t/a", nil),
		`class="btn toggle-on" style="--active-color:var(--red);--active-text:var(--red-text, var(--theme-active-text))"`,
		`style="--active-color:var(--mars);--active-text:white;--inactive-color:#334455;--inactive-text:white;--unavailable-text:white"`,
		`class="side-button side-toggle toggle-on" style="--active-color:var(--red);--active-text:var(--red-text, var(--theme-active-text));--inactive-color:var(--gray);--inactive-text:var(--gray-text, var(--theme-inactive-text))"`,
		`class="pill pill-toggle pill-on" style="--active-color:var(--sunflower);--active-text:white;--inactive-color:#334455;--inactive-text:white;--unavailable-text:white"`,
		`;color:var(--ice)">Label</div>`,
		// Its own colors give the panel's floods a look, and live slots,
		// of its own: the stream redraws each in its colors.
		`sse-swap="ctl-floods-0"`, `sse-swap="side-floods-1"`)

	// Unavailable or unknown, a button is neither lit nor off, and says so.
	gone := st.Controls[2]
	for _, state := range []string{"unavailable", "unknown"} {
		frag, err := srv.render.FragmentHTML("toggle", newToggle(gone, gone.Look, 0, ha.State{State: state}, false))
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, frag, `class="btn toggle-unavailable" style="--unavailable-color:#111111" aria-pressed="false">Gone &middot; Unavailable</button>`)
	}
}

// A cell or readout whose entity is unavailable or unknown takes the
// theme's unavailable colors, as a button does, never a positional color,
// a state's or a level's.
func TestMissingTakesUnavailableColor(t *testing.T) {
	srv := exampleServer(t)
	for _, raw := range []string{"unavailable", "unknown"} {
		cell, err := srv.render.FragmentHTML("cell", view.RenderTile(view.TileSpec{Label: "Hull"}, raw, true))
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, cell, `<span class="cell-lit lit-unavailable"></span>`)
		ro, err := srv.render.FragmentHTML("readout", view.RenderReadout(view.ReadoutSpec{Label: "Power", Max: 100, Unit: "W",
			Colors: view.EvenColors([]string{"var(--level-low)", "var(--level-high)"}, 0, 100)}, raw, true))
		if err != nil {
			t.Fatal(err)
		}
		mustContain(t, ro, `class="ro-value ro-missing">----<`, `class="ro-chip ro-missing">`)
		if strings.Contains(ro, "level-") {
			t.Errorf("a missing readout takes a level color: %s", ro)
		}
	}
	css := get(t, srv.Handler(), "/_/static/components.compat.css", nil)
	mustContain(t, css,
		`.dash-live .cell-lit.lit-unavailable { background-color: var(--unavailable-color`,
		`.dash-live .cell-lit.lit-unavailable ~ span { color: var(--unavailable-text`,
		`.ro-value.ro-missing { color: var(--unavailable-text`,
		`.ro-chip.ro-missing { background: var(--unavailable-color`)
}
