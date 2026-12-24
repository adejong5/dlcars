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

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
)

// pagesSite shows one light on two pages, as a cell and as a control.
const pagesSite = `
controls:
  bridge: { name: Bridge, entity: light.bridge }
pages:
  - path: a
    title: A
    quick_actions: [bridge]
    columns:
      - - type: cells
          items: [{ entity: light.bridge }]
  - path: b
    title: B
    quick_actions: [bridge]
    columns:
      - - type: cells
          items: [{ entity: light.bridge }]
`

// A page's stream carries its own elements and the site's controls; a
// stream without a page, or with one the site doesn't have, carries every
// page's.
func TestSSEPage(t *testing.T) {
	st, err := site.Parse("t.yaml", []byte(pagesSite))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("t", "t.yaml", st)
	mustContain(t, get(t, srv.Handler(), "/t/b", nil), `sse-connect="_/sse?boot=`+render.BootID()+`&amp;page=b&amp;theme="`)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// events is what a stream with query sends when the light changes, up
	// to the control's buttons.
	events := func(query string) []string {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse?boot="+render.BootID()+query, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		rd := bufio.NewReader(resp.Body)
		rd.ReadString('\n') // ": connected"
		srv.src.CallService("light", "toggle", nil, map[string]any{"entity_id": "light.bridge"})
		// The cells come first, then the control's buttons.
		var got []string
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				t.Fatalf("%q: stream ended after %v: %v", query, got, err)
			}
			ev, ok := strings.CutPrefix(strings.TrimSpace(line), "event: ")
			if !ok {
				continue
			}
			if strings.HasPrefix(ev, "ctl-bridge") {
				break
			}
			got = append(got, ev)
		}
		return got
	}
	for query, want := range map[string]string{"&page=a": "a-0", "&page=b": "b-0", "": "a-0 b-0", "&page=gone": "a-0 b-0"} {
		if got := events(query); strings.Join(got, " ") != want {
			t.Errorf("%q: elements %v, want %s", query, got, want)
		}
	}
}

// A burst of changes, as when Home Assistant restarts, reaches a page
// whole: the slider changed in the middle of it is redrawn, however far
// behind the stream falls. The stream is held up here by holding the lock
// it takes to read the site.
func TestSSEBurst(t *testing.T) {
	var y strings.Builder
	y.WriteString("pages:\n  - path: a\n    title: A\n    columns:\n      - - type: slider\n          entity: light.bridge\n          preset: pills-basic\n        - type: cells\n          items:\n")
	const n = 300
	for i := range n {
		fmt.Fprintf(&y, "            - { entity: switch.burst_%03d }\n", i)
	}
	st, err := site.Parse("t.yaml", []byte(y.String()))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("t", "t.yaml", st)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse?boot="+render.BootID()+"&page=a", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // ": connected"

	srv.mu.Lock() // the stream stops at its first change
	toggle := func(id string) {
		srv.src.CallService("switch", "toggle", nil, map[string]any{"entity_id": id})
	}
	for range 3 {
		for i := range n {
			toggle(fmt.Sprintf("switch.burst_%03d", i))
		}
	}
	srv.src.CallService("light", "turn_on", map[string]any{"brightness": 51.0}, map[string]any{"entity_id": "light.bridge"})
	for i := range n {
		toggle(fmt.Sprintf("switch.burst_%03d", i))
	}
	srv.mu.Unlock()
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("the slider's redraw never came: %v", err)
		}
		if strings.TrimSpace(line) == "event: a-slider0" {
			return
		}
	}
}

// Streams that wake for the same change share one rendering of each
// fragment; a later change renders afresh, and a fragment rendered for an
// older version never replaces a newer one.
func TestSharedFrags(t *testing.T) {
	var f sharedFrags
	ix, other := &index{}, &index{}
	renders := 0
	render := func(s string) func() (string, error) {
		return func() (string, error) { renders++; return s, nil }
	}
	for range 3 {
		if got, _ := f.get(ix, "a-0", 7, render("on")); got != "on" {
			t.Fatalf("got %q", got)
		}
	}
	if renders != 1 {
		t.Errorf("%d renders for three streams at one version, want 1", renders)
	}
	if got, _ := f.get(other, "a-0", 7, render("other site")); got != "other site" || renders != 2 {
		t.Errorf("another index: %q after %d renders", got, renders)
	}
	if got, _ := f.get(ix, "a-0", 8, render("off")); got != "off" || renders != 3 {
		t.Errorf("a later version: %q after %d renders", got, renders)
	}
	if got, _ := f.get(ix, "a-0", 7, render("stale")); got != "stale" || renders != 4 {
		t.Errorf("a stream behind: %q after %d renders", got, renders)
	}
	if got, _ := f.get(ix, "a-0", 8, render("again")); got != "off" || renders != 4 {
		t.Errorf("the later version again: %q after %d renders; want the kept one", got, renders)
	}
	if _, err := f.get(ix, "b-0", 8, func() (string, error) { return "", fmt.Errorf("broken") }); err == nil {
		t.Error("no error")
	}
	if got, _ := f.get(ix, "b-0", 8, render("fixed")); got != "fixed" {
		t.Errorf("after an error: %q; want it rendered, not kept", got)
	}
}

// Two consoles on one page get the same fragment for a change, and each
// change's own: none is left with an older state.
func TestSSESharedChanges(t *testing.T) {
	st, err := site.Parse("t.yaml", []byte(pagesSite))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("t", "t.yaml", st)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var streams []*bufio.Reader
	for range 2 {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse?boot="+render.BootID()+"&page=a", nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		rd := bufio.NewReader(resp.Body)
		rd.ReadString('\n') // ": connected"
		streams = append(streams, rd)
	}
	// cell reads a stream up to the cell's next fragment.
	cell := func(rd *bufio.Reader) string {
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				t.Fatalf("no fragment for the cell: %v", err)
			}
			if strings.TrimSpace(line) == "event: a-0" {
				data, _ := rd.ReadString('\n')
				return data
			}
		}
	}
	var last string
	for _, service := range []string{"turn_on", "turn_off", "turn_on"} {
		srv.src.CallService("light", service, nil, map[string]any{"entity_id": "light.bridge"})
		want := `class="val">` + strings.TrimPrefix(service, "turn_") + `<`
		first := cell(streams[0])
		if second := cell(streams[1]); second != first {
			t.Errorf("%s: the streams differ:\n%s\n%s", service, first, second)
		}
		if first == last || !strings.Contains(first, want) {
			t.Errorf("%s: fragment %s; want it to show %s", service, first, want)
		}
		last = first
	}
}

// A slider redraws once a pass however many of its entities changed, and
// not for a change to something its settings don't read of another entity.
func TestSSESliderRedraws(t *testing.T) {
	st, err := site.Parse("t.yaml", []byte(`
pages:
  - path: a
    title: A
    columns:
      - - type: slider
          entity: sensor.demo_temperature
          preset: gauge-left-border
          style:
            ranges:
              - { min: "{states.input_number.demo_low.state}", max: "{states.input_number.demo_high.state}" }
              - { value: "{states.climate.bridge.attributes.target_temp_low}" }
        - type: cells
          items:
            - { entity: switch.demo_trigger }
`))
	if err != nil {
		t.Fatal(err)
	}
	srv := exampleServer(t)
	srv.SetSite("t", "t.yaml", st)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse?boot="+render.BootID()+"&page=a", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	lines := make(chan string, 100)
	go func() {
		rd := bufio.NewReader(resp.Body)
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				close(lines)
				return
			}
			lines <- strings.TrimSpace(line)
		}
	}()
	// redraws counts the slider's redraws until the stream is quiet.
	redraws := func() int {
		n := 0
		for {
			select {
			case l, ok := <-lines:
				if !ok {
					t.Fatal("the stream ended")
				}
				if l == "event: a-slider0" {
					n++
				}
			case <-time.After(700 * time.Millisecond):
				return n
			}
		}
	}
	call := func(domain, service string, data map[string]any, id string) {
		if err := srv.src.CallService(domain, service, data, map[string]any{"entity_id": id}); err != nil {
			t.Fatal(err)
		}
	}

	// The stream takes the switch's change and waits for the site; the
	// slider's three entities change meanwhile, so the next pass has them all.
	srv.mu.Lock()
	call("switch", "toggle", nil, "switch.demo_trigger")
	time.Sleep(100 * time.Millisecond)
	call("input_number", "set_value", map[string]any{"value": 60}, "input_number.demo_low")
	call("input_number", "set_value", map[string]any{"value": 80}, "input_number.demo_high")
	call("climate", "set_temperature", map[string]any{"target_temp_low": 65.0}, "climate.bridge")
	srv.mu.Unlock()
	if n := redraws(); n != 1 {
		t.Errorf("three of its entities changed: %d redraws, want 1", n)
	}

	call("climate", "set_temperature", map[string]any{"temperature": 70.0}, "climate.bridge")
	if n := redraws(); n != 0 {
		t.Errorf("an attribute it doesn't read changed: %d redraws, want 0", n)
	}
	call("climate", "set_temperature", map[string]any{"target_temp_low": 66.0}, "climate.bridge")
	if n := redraws(); n != 1 {
		t.Errorf("the attribute it reads changed: %d redraws, want 1", n)
	}
}
