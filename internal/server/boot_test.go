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
)

// A page's stream that opens with another run's boot id, or none (a page
// from before an update or a restart), is told to reload at once; one
// with this run's id, a reconnect after a blip, is not.
func TestStaleBootReloads(t *testing.T) {
	ts := httptest.NewServer(exampleServer(t).Handler())
	defer ts.Close()
	first := func(path string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+path, nil)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		rd := bufio.NewReader(resp.Body)
		for {
			line, err := rd.ReadString('\n')
			if err != nil {
				return "" // nothing before the deadline
			}
			if ev, ok := strings.CutPrefix(strings.TrimSpace(line), "event: "); ok {
				return ev
			}
		}
	}
	for _, path := range []string{"/ex/_/sse?boot=0123456789abcdef", "/ex/_/sse", "/_/sse?watch=site&boot=old"} {
		if ev := first(path); ev != "reload" {
			t.Errorf("%s: first event %q, want reload", path, ev)
		}
	}
	for _, path := range []string{"/ex/_/sse?boot=" + render.BootID(), "/_/sse?watch=site&boot=" + render.BootID()} {
		if ev := first(path); ev == "reload" {
			t.Errorf("%s: reloaded on this run's boot id", path)
		}
	}
}
