package server

import (
	"bufio"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/site"
)

// A site's own sidebar takes the page blocks' place: its buttons as a
// panel's, its page links numbered, its entity buttons kept up to date.
func TestCustomSidebar(t *testing.T) {
	st, err := site.Parse("t.yaml", []byte(`
controls:
  bridge: { name: Bridge, entity: light.bridge }
panels:
  - buttons:
      - { entity: light.bridge, name: Panel }
sidebar:
  - { tap_action: { action: navigate, navigation_path: /a } }
  - { entity: light.bridge, name: Lights, states: { "on": LIT, "off": DARK } }
  - { tap_action: { action: navigate, navigation_path: /b }, name: Deck }
  - { entity: input_select.deck, show_name: false, color: { active: red, unavailable: "#111111" } }
  - { entity: input_select.crew }
  - { control: bridge }
  - { name: 47-0251 }
pages:
  - path: a
    title: A
    columns: [[{ type: cells, items: [{ entity: sensor.demo_temperature }] }]]
  - path: b
    title: B
    columns: [[{ type: cells, items: [{ entity: sensor.demo_temperature }] }]]
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.src.CallService("light", "turn_off", nil, map[string]any{"entity_id": "light.bridge"})
	srv.src.CallService("input_select", "select_option", map[string]any{"option": "unavailable"}, map[string]any{"entity_id": "input_select.deck"})
	srv.src.CallService("input_select", "select_option", map[string]any{"option": "not_home"}, map[string]any{"entity_id": "input_select.crew"})
	srv.SetSite("t", "t.yaml", st)
	page := get(t, srv.Handler(), "/t/a", nil)
	mustContain(t, page,
		`<div class="blocks site-sidebar side-blocks" data-side="579.00">`,
		`<a class="side-button here" href="a" style="background-color:var(--block-4-fill)">03<span class="block-code">-A</span></a>`,
		`<span class="side-slot" sse-swap="state-1"><div class="side-button side-state toggle-off" style="--inactive-color:var(--block-5-fill);--inactive-text:var(--block-5-text, var(--theme-inactive-text))">Lights &middot; DARK</div></span>`,
		`href="b" style="background-color:var(--block-6-fill);color:var(--block-6-text, black)">04<span class="block-code">-Deck</span></a>`,
		// Unavailable, in its own colors; its name hidden but read out.
		`<div class="side-button side-state toggle-unavailable" style="--active-color:var(--red);--active-text:var(--red-text, var(--theme-active-text));--inactive-color:var(--block-7-fill);--inactive-text:var(--block-7-text, var(--theme-inactive-text));--unavailable-color:#111111" aria-label="input_select.deck Unavailable" title="input_select.deck">Unavailable</div>`,
		// Neither on nor off: off, its state's words spaced, under the
		// entity's name (its id, with no friendly name).
		`<div class="side-button side-state toggle-off" style="--inactive-color:var(--block-8-fill);--inactive-text:var(--block-8-text, var(--theme-inactive-text))">input_select.crew &middot; not home</div>`,
		`sse-swap="side-bridge-0"`,
		`<div class="side-button side-label" style="background-color:var(--block-5-fill);color:var(--block-5-text, black)">47-0251</div>`,
		`<div class="block block-10">10</div>`,
		// In the panel, unnumbered.
		`sse-swap="state-0"`, `>Panel &middot; off</div>`)
	if strings.Contains(page, `class="block block-3`) {
		t.Error("the page blocks are drawn too")
	}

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
	srv.src.CallService("light", "turn_on", nil, map[string]any{"entity_id": "light.bridge"})
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatal("state-1 not sent")
		}
		if strings.TrimSpace(line) == "event: state-1" {
			data, _ := rd.ReadString('\n')
			if !strings.Contains(data, `<div class="side-button side-state toggle-on" style="--inactive-color:var(--block-5-fill);--inactive-text:var(--block-5-text, var(--theme-inactive-text))">Lights &middot; LIT</div>`) {
				t.Errorf("state-1: %s", data)
			}
			return
		}
	}
}

// More pages than 03 to 09 number on, in 04's to 08's colors in turn,
// and the closing block after them.
func TestManyPages(t *testing.T) {
	var b strings.Builder
	b.WriteString("pages:\n")
	for i := 0; i < 9; i++ {
		fmt.Fprintf(&b, "  - { path: p%d, title: P%d, columns: [[{ type: cells, items: [{ entity: sensor.demo_temperature }] }]] }\n", i, i)
	}
	st, err := site.Parse("t.yaml", []byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("t", "t.yaml", st)
	page := get(t, srv.Handler(), "/t/p8", nil)
	mustContain(t, page,
		`<a class="block block-3" href="p0">03<span class="block-code">-P0</span></a>`,
		`<a class="block block-9" href="p6">09<span class="block-code">-P6</span></a>`,
		`<a class="block block-4" href="p7">10<span class="block-code">-P7</span></a>`,
		`<a class="block block-5 here" href="p8">11<span class="block-code">-P8</span></a>`,
		`<div class="block block-10">12</div>`)
	if strings.Contains(page, "&nbsp;</div>") {
		t.Error("fillers after nine pages")
	}
}
