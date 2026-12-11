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
	"github.com/adejong5/dlcars/internal/site"
)

// pagesSite shows one light on two pages, as a cell and as a control.
const pagesSite = `
controls:
  bridge: { name: Bridge, entity: light.bridge }
pages:
  - slug: a
    title: A
    controls: [bridge]
    columns:
      - - type: cells
          items: [{ entity: light.bridge }]
  - slug: b
    title: B
    controls: [bridge]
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
	mustContain(t, get(t, srv.Handler(), "/t/b", nil), `sse-connect="_/sse?boot=`+render.BootID()+`&amp;page=b"`)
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
