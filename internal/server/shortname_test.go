package server

import (
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// shortSite has a short name on each kind of thing that shows a name.
const shortSite = `
controls:
  eng: { name: Main Engineering Lights, short_name: ENG LTS, entity: light.engineering, show_state: true }
  hall: { name: Hall, short_name: HL, entity: light.hall, show_name: false }
panels:
  - buttons:
      - { control: eng }
      - { name: Main Engineering, short_name: ENG, tap_action: { action: navigate, navigation_path: /b } }
      - { name: Deck Plan, short_name: DP }
      - { entity: binary_sensor.deck_motion, name: Deck Motion, short_name: DM }
sidebar:
  - { name: Operations Page, short_name: OPS, tap_action: { action: navigate, navigation_path: /a } }
pages:
  - path: a
    title: Operations
    quick_actions: [eng, hall]
    columns:
      - - type: readouts
          items: [{ entity: sensor.warp_core, name: Warp Core Temperature, short_name: CORE }]
        - type: cells
          items: [{ entity: sensor.crew, name: Crew Aboard, short_name: CREW }]
        - type: bars
          items: [{ entity: sensor.uplink, name: Uplink Speed, short_name: UP, max: 10 }]
        - type: meters
          items: [{ entity: sensor.power, name: Power Draw, short_name: PWR, max: 10 }]
        - type: controls
          groups: [[eng]]
  - path: b
    title: Engineering
    columns:
      - - type: cells
          items: [{ entity: sensor.crew, name: Crew }]
`

// The screen shows a short name; a button's or link's aria-label is the
// name and then the short name (and the state it shows); anything else
// hides the short name from screen readers and gives them the name.
func TestShortNames(t *testing.T) {
	srv := themeServer(t, "", shortSite)
	srv.src.CallService("light", "turn_on", nil, map[string]any{"entity_id": "light.engineering"})
	body := get(t, srv.Handler(), "/t/a", nil)
	mustContain(t, body,
		// a quick action, a controls section's pill and a panel's control
		`aria-pressed="true" aria-label="Main Engineering Lights, ENG LTS On">ENG LTS &middot; On</button>`,
		`aria-label="Main Engineering Lights, ENG LTS On"`+"\n    "+`hx-post="_/action/eng?s=pill&amp;look=`,
		`>ENG LTS<span class="val">On</span></button>`,
		`aria-label="Main Engineering Lights, ENG LTS On"`+"\n    "+`hx-post="_/action/eng?s=side&amp;look=`,
		// a hidden name keeps its aria-label and tooltip
		`aria-label="Hall" title="Hall">&nbsp;</button>`,
		// page links, numbered in the frame's sidebar
		`href="b" style="background-color:var(--block-5-fill);color:var(--block-5-text, black)" aria-label="Main Engineering, ENG">ENG</a>`,
		`aria-label="03-Operations Page, OPS">03<span class="block-code">-OPS</span></a>`,
		// a label and an entity button
		`><span aria-hidden="true">DP</span><span class="sr-only">Deck Plan</span></div>`,
		`><span><span aria-hidden="true">DM</span><span class="sr-only">Deck Motion</span> &middot; `,
		// items
		`<span class="ro-label"><span aria-hidden="true">CORE</span><span class="sr-only">Warp Core Temperature</span></span>`,
		`<span><span aria-hidden="true">CREW</span><span class="sr-only">Crew Aboard</span></span><span class="val`,
		`<span class="bar-label"><span aria-hidden="true">UP</span><span class="sr-only">Uplink Speed</span></span>`,
		`<span class="meter-label"><span aria-hidden="true">PWR</span><span class="sr-only">Power Draw</span></span>`,
		// names in their own case: the stylesheet draws capitals
		`<div class="banner">Operations</div>`,
	)

	// A press answers with the same button.
	rr := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rr, htmxPost("/t/_/action/eng?s=pill&look=0"))
	mustContain(t, rr.Body.String(), `aria-label="Main Engineering Lights, ENG`, `>ENG LTS<span class="val">`)

	// On another page, the link to it is lit.
	mustContain(t, get(t, srv.Handler(), "/t/b", nil), `<a class="side-button here" href="b" style="background-color:var(--block-5-fill)" aria-label="Main Engineering, ENG">ENG</a>`)

	// Without short names, nothing of this is drawn.
	plain := get(t, themeServer(t, "", regexp.MustCompile(`, short_name: [A-Z ]+`).ReplaceAllString(shortSite, "")).Handler(), "/t/a", nil)
	if strings.Contains(plain, "sr-only") || strings.Contains(plain, `aria-label="Main Engineering`) {
		t.Error("a page without short names has screen reader text")
	}
	mustContain(t, plain, `>Main Engineering Lights &middot; `, `<span>Crew Aboard</span><span class="val`,
		`<span class="ro-label">Warp Core Temperature</span>`, `03<span class="block-code">-Operations Page</span>`, `>Deck Plan</div>`)
}

// A short name without a name gives screen readers the entity's name.
func TestShortNameDefaultName(t *testing.T) {
	srv := themeServer(t, "", `
pages:
  - path: a
    title: A
    columns:
      - - type: readouts
          items: [{ entity: sensor.warp_core, short_name: CORE }]
`)
	mustContain(t, get(t, srv.Handler(), "/t/a", nil), `<span aria-hidden="true">CORE</span><span class="sr-only">sensor.warp_core</span>`)
}

// Page codes are the pages' titles as written.
func TestPageCodesInTheirCase(t *testing.T) {
	srv := themeServer(t, "", `
title: Enterprise
pages:
  - path: a
    title: Main Bridge
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`)
	mustContain(t, get(t, srv.Handler(), "/t/a", nil), `03<span class="block-code">-Main Bridge</span>`, `<div class="banner">Enterprise • Main Bridge</div>`)
}

// A page link with a short name whose name is a template is swapped whole,
// so its aria-label follows the name; it has no slot for its text.
func TestShortNameLiveLink(t *testing.T) {
	srv := themeServer(t, "", `
panels:
  - buttons:
      - { name: "{{ states('input_text.deck') }}", short_name: DK, tap_action: { action: navigate, navigation_path: /a } }
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.x }] }]]
`)
	ix, _ := srv.siteIndex("t")
	if _, ok := ix.pageSlots["slot-panel0-0"]; ok {
		t.Error("a text slot for a button with a short name")
	}
	if ps, ok := ix.pageSlots["a-slot-panel0-0-link"]; !ok || len(ps.Tids) != 1 {
		t.Errorf("the whole button's slot: %+v %v", ps, ok)
	}
	mustContain(t, get(t, srv.Handler(), "/t/a", nil), `<span class="side-slot" sse-swap="a-slot-panel0-0-link"><a class="side-button here"`, `, DK">DK</a>`)
}
