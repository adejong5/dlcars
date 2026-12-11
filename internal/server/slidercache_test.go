package server

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

func sliderDraws(srv *Server) int64 { return srv.sliderDrawings.draws.Load() }

// A slider's drawing is kept for the same request, and shared by requests
// that come while it is drawn; a change of its entity, its size or a move
// draws it again.
func TestSliderKept(t *testing.T) {
	srv := sliderServer(t)
	h := srv.Handler()
	const path = "/ex/_/cells/bridge-slider0?w=400&h=60"

	var wg sync.WaitGroup
	parts := make([]string, 8)
	for i := range parts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
			parts[i] = rr.Body.String()
		}()
	}
	wg.Wait()
	for _, p := range parts[1:] {
		if p != parts[0] || !strings.Contains(p, `id="bridge-slider0-draw"`) {
			t.Fatal("requests got different drawings")
		}
	}
	if d := sliderDraws(srv); d != 1 {
		t.Fatalf("%d concurrent requests drew the slider %d times, want once", len(parts), d)
	}
	get(t, h, path, nil)
	if d := sliderDraws(srv); d != 1 {
		t.Errorf("the kept drawing was drawn again: %d", d)
	}

	get(t, h, "/ex/_/cells/bridge-slider0?w=300&h=60", nil)
	if d := sliderDraws(srv); d != 2 {
		t.Errorf("another size: %d drawings, want 2", d)
	}
	srv.src.CallService("light", "turn_on", map[string]any{"brightness": 51.0}, map[string]any{"entity_id": "light.bridge"})
	get(t, h, path, nil)
	if d := sliderDraws(srv); d != 3 {
		t.Errorf("after its entity changed: %d drawings, want 3", d)
	}

	// a move is drawn every time, and isn't kept
	for range 2 {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, sliderPost("bridge-slider0", url.Values{"v": {"40"}, "w": {"400"}, "h": {"60"}}))
		if rr.Code != http.StatusOK {
			t.Fatalf("move: %d", rr.Code)
		}
	}
	if d := sliderDraws(srv); d != 3 {
		t.Errorf("moves were counted as kept drawings: %d", d)
	}
}
