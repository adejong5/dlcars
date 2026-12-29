package server

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/site"
)

// confirmSite has controls that ask before they act: a lock, a cover with
// a question of its own, and a light the captain isn't asked about.
const confirmSite = `
controls:
  door: { name: Front Door, entity: lock.front_door, tap_action: { action: toggle, confirmation: true } }
  garage:
    name: Garage
    entity: cover.garage_door
    tap_action:
      action: perform-action
      perform_action: cover.open_cover
      target: { entity_id: cover.garage_door }
      confirmation: { text: "Open the garage to the street?" }
  heater:
    name: Heater
    entity: switch.heater
    tap_action: { action: toggle, confirmation: { exemptions: [{ user: mock-user-captain }] } }
  lamp: { name: Lamp, entity: light.lamp }
panels:
  - buttons: [{ control: door }]
pages:
  - path: a
    title: A
    quick_actions: [door, garage, heater, lamp]
    columns:
      - - type: cells
          items: [{ entity: light.lamp }]
`

func confirmServer(t *testing.T) *Server {
	t.Helper()
	st, err := site.Parse("t.yaml", []byte(confirmSite))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("t", "t.yaml", st)
	return srv
}

func press(t *testing.T, srv *Server, target string) string {
	t.Helper()
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, htmxPost(target))
	if rr.Code != 200 {
		t.Fatalf("POST %s: %d %s", target, rr.Code, rr.Body.String())
	}
	return rr.Body.String()
}

// A press of a control with a confirmation asks, naming what it will do,
// and calls nothing; the answer, posted with confirm, calls it.
func TestConfirmation(t *testing.T) {
	srv := confirmServer(t)
	srv.src.CallService("lock", "lock", nil, map[string]any{"entity_id": "lock.front_door"})
	mustContain(t, get(t, srv.Handler(), "/t/a", nil), `<div id="confirm-overlay"></div>`)

	body := press(t, srv, "/t/_/action/door?look=0")
	if stateOf(srv, "lock.front_door") != "locked" {
		t.Fatal("a press with a confirmation unlocked the door")
	}
	mustContain(t, body,
		`aria-pressed="true">Front Door</button>`, // the button as it was
		`<div id="confirm-overlay" hx-swap-oob="true">`,
		`role="alertdialog"`,
		`<p class="confirm-question" id="confirm-question">Unlock Front Door?</p>`,
		`data-confirm-cancel autofocus>Cancel</button>`,
		`hx-post="_/action/door?confirm=1&amp;look=0" hx-target="[sse-swap=&#34;ctl-door-0&#34;]" hx-swap="innerHTML">Unlock Front Door</button>`)

	body = press(t, srv, "/t/_/action/door?confirm=1&look=0")
	if stateOf(srv, "lock.front_door") != "unlocked" {
		t.Fatalf("the answer didn't unlock the door: %s", stateOf(srv, "lock.front_door"))
	}
	if strings.Contains(body, "confirm-overlay") {
		t.Error("the answer asked again")
	}
	mustContain(t, body, `aria-pressed="false">Front Door</button>`)

	// A toggle's answer follows the state: unlocked, it locks.
	mustContain(t, press(t, srv, "/t/_/action/door?look=0"), `>Lock Front Door?</p>`, `>Lock Front Door</button>`)
	// A sidebar's button is answered in its own slot.
	mustContain(t, get(t, srv.Handler(), "/t/a", nil), `sse-swap="side-door-0"`)
	mustContain(t, press(t, srv, "/t/_/action/door?s=side&look=0"), `hx-target="[sse-swap=&#34;side-door-0&#34;]"`)

	// A question of its own; a perform-action's verb.
	before := stateOf(srv, "cover.garage_door")
	mustContain(t, press(t, srv, "/t/_/action/garage?look=0"), `>Open the garage to the street?</p>`, `>Open Garage</button>`)
	if stateOf(srv, "cover.garage_door") != before {
		t.Error("a press with a confirmation opened the garage")
	}

	// A control without one acts at once.
	srv.src.CallService("light", "turn_off", nil, map[string]any{"entity_id": "light.lamp"})
	if body := press(t, srv, "/t/_/action/lamp?look=0"); strings.Contains(body, "confirm") || stateOf(srv, "light.lamp") != "on" {
		t.Errorf("the lamp asked or didn't turn on: %s", body)
	}
}

// A console that stands for an exempt user isn't asked; another is, and a
// browser that isn't a paired console is.
func TestConfirmationExemptions(t *testing.T) {
	srv := confirmServer(t)
	store, _ := devices.Open(t.TempDir() + "/devices.json")
	srv.SetDevices(store)
	admin := &exchange{t: t, h: srv.Handler(), cookies: map[string]string{}}
	captain, _ := pairConsole(t, srv, admin, "Bridge", "t", "mock-user-captain")
	galley, _ := pairConsole(t, srv, admin, "Galley", "t", "")
	htmx := map[string]string{"HX-Request": "true"}
	heater := map[string]any{"entity_id": "switch.heater"}

	srv.src.CallService("switch", "turn_off", nil, heater)
	if body := galley.do("POST", "/t/_/action/heater?look=0", nil, htmx).Body.String(); !strings.Contains(body, ">Turn On Heater?</p>") || stateOf(srv, "switch.heater") != "off" {
		t.Errorf("a console without a user wasn't asked: %s", body)
	}
	if body := captain.do("POST", "/t/_/action/heater?look=0", nil, htmx).Body.String(); strings.Contains(body, "confirm-overlay") || stateOf(srv, "switch.heater") != "on" {
		t.Errorf("the exempt captain was asked, or the heater stayed off: %s", body)
	}
	// Exempt from the heater's question only.
	if body := captain.do("POST", "/t/_/action/door?look=0", nil, htmx).Body.String(); !strings.Contains(body, "confirm-overlay") {
		t.Errorf("the captain wasn't asked about the door: %s", body)
	}
}

// A confirmation's answer says what the call does.
func TestActionVerb(t *testing.T) {
	for in, want := range map[string]string{
		"turn_on": "Turn On", "turn_off": "Turn Off", "toggle": "Toggle", "unlock": "Unlock", "lock": "Lock",
		"open_cover": "Open", "close_cover": "Close", "close_valve": "Close", "press": "Press",
		"set_temperature": "Set Temperature", "reload": "Reload",
	} {
		if got := actionVerb(in); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
