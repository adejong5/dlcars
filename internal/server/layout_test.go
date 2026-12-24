package server

import (
	"bufio"
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/adejong5/dlcars/internal/render"
)

// layoutSite writes a page's screen, a column's width, a chart's height,
// a picture's link and a sidebar link as templates.
const layoutSite = `
sidebar:
  - { name: Go, tap_action: { action: navigate, navigation_path: "/{states.input_text.target.state}" } }
  - { name: A, tap_action: { action: navigate, navigation_path: /a } }
  - { name: B, tap_action: { action: navigate, navigation_path: /b } }
pages:
  - path: a
    title: A
    screen: "{states.input_text.screen.state}"
    columns:
      - width: "{states.input_text.width.state}"
        sections:
          - type: chart
            height: "{states.input_text.height.state}"
            sources: [{ entity: sensor.demo_temperature }]
  - path: b
    title: B
    columns: [[{ type: cells, items: [{ entity: sensor.demo_temperature }] }]]
`

// streamQuery is the query a page's stream opens with, from its page.
func streamQuery(t *testing.T, body string) string {
	t.Helper()
	m := regexp.MustCompile(`sse-connect="_/sse\?([^"]*)"`).FindStringSubmatch(body)
	if m == nil {
		t.Fatal("the page has no stream")
	}
	return html.UnescapeString(m[1])
}

// A page is drawn with its layout templates' results; one that isn't what
// the setting takes keeps the last good, and the Core says why.
func TestLayoutTemplates(t *testing.T) {
	srv := themeServer(t, "", layoutSite)
	for id, v := range map[string]string{"screen": "1280x800", "width": "300", "height": "12rem", "target": "b"} {
		setText(srv, "input_text."+id, v)
	}
	a := serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	mustContain(t, a, `data-screen-w="1280" data-screen-h="800"`)
	mustContain(t, a, `class="chart" id="a-chart0"`)
	mustContain(t, a, `style="height:12rem"`)
	mustContain(t, a, `style="flex-basis:300px"`)
	mustContain(t, a, `<span class="side-slot" sse-swap="a-slot-side-0-link"><a class="side-button" href="b"`)
	if q := streamQuery(t, a); !strings.Contains(q, "&layout=") {
		t.Errorf("stream %q carries no layout", q)
	}

	// A screen out of bounds and a link to no page: the last good ones.
	setText(srv, "input_text.screen", "10x10")
	setText(srv, "input_text.target", "gone")
	a = serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	mustContain(t, a, `data-screen-w="1280"`)
	mustContain(t, a, `<a class="side-button" href="b"`)
	deadline := time.Now().Add(5 * time.Second)
	for w := strings.Join(warningsOf(srv), "\n"); !strings.Contains(w, `"/gone", which is not one of the pages`) || !strings.Contains(w, "is not a screen"); w = strings.Join(warningsOf(srv), "\n") {
		if time.Now().After(deadline) {
			t.Fatalf("warnings %v", warningsOf(srv))
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Until a result, each setting takes its default: the default screen,
// and a link with no page shows as a label.
func TestLayoutDefaults(t *testing.T) {
	srv := themeServer(t, "", strings.NewReplacer("{states.input_text.target.state}", "{{ states('input_text.no_target') }}",
		"{states.input_text.screen.state}", "{{ states('input_text.no_screen') | upper }}").Replace(layoutSite))
	ix, _ := srv.siteIndex("t")
	p := ix.pageBySlug["a"]
	if sc := srv.pageScreen(ix, p); sc.W != 1920 || sc.H != 1080 {
		t.Errorf("screen %v until a result", sc)
	}
	if got := srv.buttonPage(ix, "slot-side-0", ix.site.Sidebar[0]); got != "" {
		t.Errorf("link to %q until a result", got)
	}
}

// A new layout result reloads the pages it lays out, at most once a gap:
// a sidebar link's every page, a page's screen only that page.
func TestLayoutReload(t *testing.T) {
	const gap = 300 * time.Millisecond
	srv := themeServer(t, "", layoutSite)
	srv.themes.gap = gap
	for id, v := range map[string]string{"screen": "1280x800", "width": "300", "height": "12rem", "target": "b"} {
		setText(srv, "input_text."+id, v)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	open := func(page string) <-chan string {
		body := serve(t, srv, httptest.NewRequest("GET", "/t/"+page, nil)).Body.String()
		q := streamQuery(t, body)
		layout := ""
		if i := strings.Index(q, "&layout="); i >= 0 {
			layout = q[i+len("&layout="):]
		}
		theme := strings.TrimPrefix(regexp.MustCompile(`theme=[^&]*`).FindString(q), "theme=")
		return themeStream(t, ts, page, theme+"&layout="+layout, 2*time.Second)
	}
	reloads := func(c <-chan string, d time.Duration) bool {
		timeout := time.After(d)
		for {
			select {
			case ev, ok := <-c:
				if !ok {
					return false
				}
				if ev == evReload {
					return true
				}
			case <-timeout:
				return false
			}
		}
	}

	a, b := open("a"), open("b")
	setText(srv, "input_text.screen", "1024x600")
	if !reloads(a, time.Second) {
		t.Error("page a's screen changed: no reload")
	}
	if reloads(b, 2*gap) {
		t.Error("page a's screen reloaded page b")
	}

	// A sidebar link lays nothing out: the stream swaps the button, lit
	// on its own page, and no page reloads.
	setText(srv, "input_text.screen", "1024x600")
	time.Sleep(gap) // the gap since page a's reload ends
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/t/_/sse?boot="+render.BootID()+"&page=a&"+streamQuery(t, serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()), nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	rd := bufio.NewReader(resp.Body)
	rd.ReadString('\n') // ": connected"
	setText(srv, "input_text.target", "a")
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatalf("no link event: %v", err)
		}
		ev, ok := strings.CutPrefix(strings.TrimSpace(line), "event: ")
		if !ok {
			continue
		}
		if ev == evReload {
			t.Fatal("the link's change reloaded the page")
		}
		if ev == "a-slot-side-0-link" {
			data, _ := rd.ReadString('\n')
			if !strings.Contains(data, `class="side-button here" href="a"`) {
				t.Errorf("link %s", data)
			}
			return
		}
	}
}

// A picture's link written as a template lies over the picture in its own
// slot: a new result swaps the link alone, never the image.
func TestPictureLinkSlot(t *testing.T) {
	srv := themeServer(t, "", `
pages:
  - path: a
    title: A
    columns:
      - - { type: picture, image_entity: camera.demo, tap_action: { action: navigate, navigation_path: "/{states.input_text.target.state}" } }
  - path: b
    title: B
    columns: [[{ type: cells, items: [{ entity: sensor.demo_temperature }] }]]
`)
	setText(srv, "input_text.target", "b")
	a := serve(t, srv, httptest.NewRequest("GET", "/t/a", nil)).Body.String()
	mustContain(t, a, `<div class="picture-linked">`)
	mustContain(t, a, `<div sse-swap="a-sec0-link"><a class="picture-link picture-over" href="b" aria-label="B"></a></div>`)
	ix, _ := srv.siteIndex("t")
	frag, err := srv.slotFrag(ix.pageSlots["a-sec0-link"])
	if err != nil || frag != `<a class="picture-link picture-over" href="b" aria-label="B"></a>` {
		t.Errorf("the link's fragment %q, %v: want the link alone", frag, err)
	}
}
