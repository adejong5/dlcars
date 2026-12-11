package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func sliderDraws(srv *Server) int {
	srv.slides.mu.Lock()
	defer srv.slides.mu.Unlock()
	return srv.slides.draws
}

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

// When the request drawing a slider goes away before an engine is free, a
// request waiting on it draws the slider itself; a drawing that ends
// another way gives its waiters its error.
func TestSliderDrawLeaderGone(t *testing.T) {
	srv := sliderServer(t)
	sl := exIndex(srv).sliderByID["bridge-slider0"]
	r := httptest.NewRequest(http.MethodGet, "/ex/_/cells/bridge-slider0?w=400&h=60", nil)
	r.SetPathValue("site", "ex")
	req := srv.sliderRequest(r, "bridge-slider0", sl)
	b, _ := json.Marshal(req)
	key := sha256.Sum256(b)

	for _, c := range []struct {
		err   error
		draws int
	}{{context.Canceled, 1}, {errSliderStopped, 0}} {
		call := &sliderCall{done: make(chan struct{})}
		srv.slides = sliderCache{drawing: map[[32]byte]*sliderCall{key: call}}
		got := make(chan error, 1)
		go func() {
			_, err := srv.keptSliderDraw(context.Background(), "bridge-slider0", req)
			got <- err
		}()
		time.Sleep(50 * time.Millisecond) // the request is waiting on call
		srv.slides.mu.Lock()
		delete(srv.slides.drawing, key)
		srv.slides.mu.Unlock()
		call.err = c.err
		close(call.done)
		select {
		case err := <-got:
			if c.draws == 1 && err != nil {
				t.Errorf("after %v: %v, want the waiter's own drawing", c.err, err)
			}
			if c.draws == 0 && err != c.err {
				t.Errorf("after %v: %v, want the same error", c.err, err)
			}
		case <-time.After(time.Minute): // an engine starts slowly under -race
			t.Fatalf("after %v: the request never finished", c.err)
		}
		if d := sliderDraws(srv); d != c.draws {
			t.Errorf("after %v: %d drawings, want %d", c.err, d, c.draws)
		}
	}
}
