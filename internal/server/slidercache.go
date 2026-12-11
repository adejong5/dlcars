package server

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/slider"
)

// sliderCache keeps sliders' drawings, as charts' are kept: a slider shown
// on several consoles, redrawn on each when its entity changes, is drawn
// once. A drawing is kept by its whole request (the card's config, the
// entity's state and attributes, the size, the theme's colors and the
// page), so a change to any of them draws it again; and only for
// sliderFresh, in case a template ([[[ … ]]]) reads the time. Requests
// that come while the same drawing is being made share it. Moves
// (handleSlider) are never kept: each works out a service call.
type sliderCache struct {
	mu      sync.Mutex
	kept    map[[32]byte]keptSlider
	drawing map[[32]byte]*sliderCall
	draws   int // drawings made on an engine (the tests count them)
}

type keptSlider struct {
	res *slider.Result
	at  time.Time
}

// sliderCall is a drawing being made, which other requests wait for.
type sliderCall struct {
	done chan struct{} // closed when res and err are set
	res  *slider.Result
	err  error
}

// How long a slider's drawing is kept, and how many are kept at most: the
// oldest go first, whatever sizes consoles ask for.
const (
	sliderFresh = time.Minute
	slidersKept = 128
)

var errSliderStopped = errors.New("slider: the drawing stopped")

// keptSliderDraw is drawSlider for a slider's drawing as it stands (not a
// move): the drawing kept for the same request, the one being made, or a
// new one. The result is shared: don't change it.
func (s *Server) keptSliderDraw(ctx context.Context, id string, req slider.Request) (*slider.Result, error) {
	b, err := json.Marshal(req)
	if err != nil {
		return s.drawSlider(ctx, id, req)
	}
	key := sha256.Sum256(b)
	c := &s.slides
	for {
		c.mu.Lock()
		if k, ok := c.kept[key]; ok && time.Since(k.at) < sliderFresh {
			c.mu.Unlock()
			return k.res, nil
		}
		if call, ok := c.drawing[key]; ok {
			c.mu.Unlock()
			select {
			case <-call.done:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			// The request that was drawing it went away while it waited
			// for an engine: draw it for this one.
			if (errors.Is(call.err, context.Canceled) || errors.Is(call.err, context.DeadlineExceeded)) && ctx.Err() == nil {
				continue
			}
			return call.res, call.err
		}
		call := &sliderCall{done: make(chan struct{}), err: errSliderStopped}
		if c.drawing == nil {
			c.drawing = map[[32]byte]*sliderCall{}
		}
		c.drawing[key] = call
		c.draws++
		c.mu.Unlock()
		// Released however the drawing ends, a panic included, so no
		// request waits on it for ever.
		defer func() {
			c.mu.Lock()
			delete(c.drawing, key)
			if call.err == nil {
				c.keep(key, call.res, time.Now())
			}
			c.mu.Unlock()
			close(call.done)
		}()
		call.res, call.err = s.drawSlider(ctx, id, req)
		return call.res, call.err
	}
}

// keep keeps a drawing, dropping the stale ones, and the oldest past
// slidersKept. c.mu is held.
func (c *sliderCache) keep(key [32]byte, res *slider.Result, now time.Time) {
	if c.kept == nil {
		c.kept = map[[32]byte]keptSlider{}
	}
	for k, o := range c.kept {
		if now.Sub(o.at) >= sliderFresh {
			delete(c.kept, k)
		}
	}
	for len(c.kept) >= slidersKept {
		var oldest [32]byte
		first := true
		var at time.Time
		for k, o := range c.kept {
			if first || o.at.Before(at) {
				oldest, at, first = k, o.at, false
			}
		}
		delete(c.kept, oldest)
	}
	c.kept[key] = keptSlider{res: res, at: now}
}
