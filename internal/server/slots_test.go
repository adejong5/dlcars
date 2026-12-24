package server

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/tpl"
)

// slotsSite writes every page-level text, and a section's color, as
// templates.
const slotsSite = `
title: "{states.input_text.ship.state}"
sidebar:
  - { name: "{states.input_text.link.state}", tap_action: { action: navigate, navigation_path: /a } }
  - { tap_action: { action: navigate, navigation_path: /b } }
pages:
  - path: a
    title: "{states.input_text.title.state}"
    columns:
      - - type: readouts
          heading: "[[[ return states['input_text.head'].state ]]]"
          color: "{states.input_text.hue.state}"
          items: [{ entity: sensor.demo_temperature }]
  - path: b
    title: B
    banner: "{{ states('input_text.banner') }}"
    columns:
      - - type: cells
          heading: "{{ states('input_text.head') | upper }}"
          items: [{ entity: sensor.demo_temperature }]
`

// Page-level texts written as templates show their results in live slots
// when the page loads; a color result names the section in a rule.
func TestPageSlots(t *testing.T) {
	srv := themeServer(t, "", slotsSite)
	for id, v := range map[string]string{"ship": "Enterprise", "link": "Bridge link", "title": "Bridge", "head": "Helm", "hue": "#ff9900", "banner": "Main viewer"} {
		setText(srv, "input_text."+id, v)
	}
	a := serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	mustContain(t, a, `<span sse-swap="slot-site">Enterprise</span>`)
	mustContain(t, a, `<span sse-swap="slot-banner-a">ENTERPRISE • BRIDGE</span>`)
	mustContain(t, a, `<span sse-swap="slot-side-0">Bridge link</span>`)
	mustContain(t, a, `<h4><span sse-swap="a-sec0-head">Helm</span></h4>`)
	mustContain(t, a, `<div class="dash-sec" id="a-sec0">`)
	mustContain(t, a, `<style sse-swap="a-sec0-color">#a-sec0{--bezel-color:#ff9900;--ro-color:#ff9900;--ro-text:black}</style>`)
	mustContain(t, a, "<title>LCARS — Bridge</title>")

	b := serve(t, srv, httptest.NewRequest("GET", "/t/b", nil)).Body.String()
	mustContain(t, b, `<span sse-swap="slot-banner-b">Main viewer</span>`)
	// Home Assistant (the mock) can't render this one: its own text, dimmed.
	mustContain(t, b, `<span sse-swap="b-sec0-head"><span class="tpl-waiting">{{ states(&#39;input_text.head&#39;) | upper }}</span></span>`)

	// Each result maps to its slots: the title to its block's, the
	// default banner's and the link's.
	ix, _ := srv.siteIndex("t")
	title := tpl.ID(ix.pageBySlug["a"].Fields["title"])
	if got := strings.Join(ix.slotsByEnt[title], " "); got != "slot-title-a slot-banner-a" {
		t.Errorf("the title's result redraws %q", got)
	}

	// A color that isn't one: the last good one, and a warning.
	setText(srv, "input_text.hue", "red; background: url(x)")
	if v := srv.slotDraw(ix.pageSlots["a-sec0-color"]); !strings.Contains(string(v.Rule), "#ff9900") {
		t.Errorf("rule %q after a result that isn't a color, want the last good", v.Rule)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(strings.Join(warningsOf(srv), "\n"), "is not a color") {
		if time.Now().After(deadline) {
			t.Fatalf("warnings %v", warningsOf(srv))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Before its first result, a title shows its slug and a site's name LCARS;
// a link without a name follows its page's title.
func TestPageSlotDefaults(t *testing.T) {
	srv := themeServer(t, "", `
title: "{{ states('input_text.ship') | upper }}"
pages:
  - path: a
    title: "{{ states('input_text.title') | upper }}"
    columns: [[{ type: cells, items: [{ entity: sensor.demo_temperature }] }]]
`)
	ix, _ := srv.siteIndex("t")
	p := ix.pageBySlug["a"]
	// Jinja2 the mock can't render: the template's own text, dimmed.
	if v := srv.pageTitle(p); !v.Waiting || !strings.Contains(v.Text, "input_text.title") {
		t.Errorf("title %+v", v)
	}
	if v := srv.pageBanner(ix.site, p); !v.Waiting || !strings.HasPrefix(v.Text, "{{ STATES") {
		t.Errorf("banner %+v", v)
	}
	if p.Title != "a" || ix.site.Label != "LCARS" {
		t.Errorf("until a result: title %q, site %q", p.Title, ix.site.Label)
	}
	// Its block in the sidebar is the title's slot.
	body := serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	mustContain(t, body, `03<span class="block-code">-<span sse-swap="slot-title-a"><span class="tpl-waiting">`)
}

// A new result is sent on the stream to the slots drawn with it: a page's
// title to its block on every page and to its page's default banner.
func TestPageSlotStream(t *testing.T) {
	srv := themeServer(t, "", slotsSite)
	setText(srv, "input_text.ship", "Enterprise")
	setText(srv, "input_text.title", "Bridge")
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse?boot="+render.BootID()+"&page=a", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // ": connected"
	setText(srv, "input_text.title", "Engineering")
	got := map[string]string{}
	for len(got) < 2 {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended after %v: %v", got, err)
		}
		if ev, ok := strings.CutPrefix(strings.TrimSpace(line), "event: "); ok {
			data, _ := rd.ReadString('\n')
			got[ev] = strings.TrimSpace(strings.TrimPrefix(data, "data: "))
		}
	}
	if got["slot-title-a"] != "Engineering" || got["slot-banner-a"] != "ENTERPRISE • ENGINEERING" {
		t.Errorf("events %v", got)
	}
}
