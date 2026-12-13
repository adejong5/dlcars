package server

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// drawings keeps drawings, charts' or sliders', and shares the ones being
// made. A drawing is kept under its key with the version it was drawn for
// (a chart's entities' states; "" when the key says it all) until it is
// stale; when another is kept the stale ones go, and past max the oldest,
// so a console asking for size after size can't make the server keep
// more. Requests for a drawing while it is being made wait for it rather
// than draw it again.
type drawings[K comparable, V any] struct {
	max     int
	mu      sync.Mutex
	kept    map[K]keptDrawing[V]
	drawing map[drawingKey[K]]*drawCall[V]
	draws   atomic.Int64 // drawings made (the tests count them)
}

type keptDrawing[V any] struct {
	v         V
	version   string
	at, until time.Time // when it was drawn, and when it is stale
}

type drawingKey[K comparable] struct {
	key     K
	version string
}

// drawCall is a drawing being made, which other requests wait for.
type drawCall[V any] struct {
	done chan struct{} // closed when v and err are set
	v    V
	err  error
}

var errDrawStopped = errors.New("the drawing stopped")

// get returns the drawing kept under key for version, waits for the one
// being made, or makes it with draw, which also says how long it stays
// fresh. If the request making it went away while it waited for an
// engine, a request waiting on it makes it itself. The drawing is shared:
// don't change it.
func (d *drawings[K, V]) get(ctx context.Context, key K, version string, draw func() (V, time.Duration, error)) (V, error) {
	dk := drawingKey[K]{key, version}
	for {
		d.mu.Lock()
		if k, ok := d.kept[key]; ok && k.version == version && time.Now().Before(k.until) {
			d.mu.Unlock()
			return k.v, nil
		}
		if c, ok := d.drawing[dk]; ok {
			d.mu.Unlock()
			select {
			case <-c.done:
			case <-ctx.Done():
				var none V
				return none, ctx.Err()
			}
			if (errors.Is(c.err, context.Canceled) || errors.Is(c.err, context.DeadlineExceeded)) && ctx.Err() == nil {
				continue
			}
			return c.v, c.err
		}
		c := &drawCall[V]{done: make(chan struct{}), err: errDrawStopped}
		if d.drawing == nil {
			d.drawing = map[drawingKey[K]]*drawCall[V]{}
		}
		d.drawing[dk] = c
		d.mu.Unlock()
		return d.make(dk, c, draw)
	}
}

// make draws c, keeps it, and releases the requests waiting for it however
// draw ends: a panic leaves no call behind for the next requests to wait
// on, and gives the waiters errDrawStopped.
func (d *drawings[K, V]) make(dk drawingKey[K], c *drawCall[V], draw func() (V, time.Duration, error)) (V, error) {
	var fresh time.Duration
	defer func() {
		d.mu.Lock()
		delete(d.drawing, dk)
		if c.err == nil {
			now := time.Now()
			d.keep(dk, keptDrawing[V]{v: c.v, version: dk.version, at: now, until: now.Add(fresh)}, now)
		}
		d.mu.Unlock()
		close(c.done)
	}()
	d.draws.Add(1)
	c.v, fresh, c.err = draw()
	return c.v, c.err
}

// keep keeps a drawing, dropping the stale ones, and the oldest past max.
// d.mu is held.
func (d *drawings[K, V]) keep(dk drawingKey[K], k keptDrawing[V], now time.Time) {
	if d.kept == nil {
		d.kept = map[K]keptDrawing[V]{}
	}
	for key, o := range d.kept {
		if !now.Before(o.until) {
			delete(d.kept, key)
		}
	}
	delete(d.kept, dk.key) // an older version
	for len(d.kept) >= d.max {
		var oldest K
		var at time.Time
		first := true
		for key, o := range d.kept {
			if first || o.at.Before(at) {
				oldest, at, first = key, o.at, false
			}
		}
		delete(d.kept, oldest)
	}
	d.kept[dk.key] = k
}

// add keeps a drawing made elsewhere under key for version, fresh for as
// long as fresh.
func (d *drawings[K, V]) add(key K, version string, v V, fresh time.Duration) {
	d.mu.Lock()
	defer d.mu.Unlock()
	now := time.Now()
	d.keep(drawingKey[K]{key, version}, keptDrawing[V]{v: v, version: version, at: now, until: now.Add(fresh)}, now)
}

// forget drops the drawings kept whose keys match.
func (d *drawings[K, V]) forget(match func(K) bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for key := range d.kept {
		if match(key) {
			delete(d.kept, key)
		}
	}
}
