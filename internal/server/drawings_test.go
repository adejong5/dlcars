package server

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// Drawings kept are bounded: stale ones go when another is kept, and past
// max the oldest; one is kept per key, for the version it was drawn for.
func TestDrawingsKept(t *testing.T) {
	d := &drawings[string, int]{max: 8}
	now := time.Now()
	keep := func(key, version string, at time.Time, fresh time.Duration) {
		d.keep(drawingKey[string]{key, version}, keptDrawing[int]{version: version, at: at, until: at.Add(fresh)}, now)
	}
	keep("stale", "", now.Add(-time.Minute), 59*time.Second)
	keep("fresh", "", now, time.Minute)
	if _, ok := d.kept["stale"]; ok {
		t.Error("a stale drawing was kept")
	}
	keep("fresh", "v2", now, time.Minute)
	if k := d.kept["fresh"]; len(d.kept) != 1 || k.version != "v2" {
		t.Errorf("another version: %v", d.kept)
	}
	for i := range 2 * d.max {
		keep(fmt.Sprint("size", i), "", now.Add(time.Duration(i+1)*time.Millisecond), time.Minute)
	}
	if len(d.kept) != d.max {
		t.Errorf("%d drawings kept, want %d", len(d.kept), d.max)
	}
	if _, ok := d.kept["fresh"]; ok {
		t.Error("the oldest drawing was kept past the bound")
	}
	if _, ok := d.kept[fmt.Sprint("size", 2*d.max-1)]; !ok {
		t.Error("the newest drawing was dropped")
	}
	d.forget(func(key string) bool { return key != "size0" })
	if len(d.kept) != 0 {
		t.Errorf("forget left %v", d.kept)
	}
}

// Requests for a drawing while it is made share it; a later one gets it
// kept, until its version changes.
func TestDrawingsShared(t *testing.T) {
	d := &drawings[string, int]{max: 8}
	release := make(chan struct{})
	draw := func() (int, time.Duration, error) {
		<-release
		return int(d.draws.Load()), time.Minute, nil
	}
	var wg sync.WaitGroup
	got := make([]int, 8)
	for i := range got {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got[i], _ = d.get(context.Background(), "k", "v1", draw)
		}()
	}
	for d.draws.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(20 * time.Millisecond) // the others are waiting
	close(release)
	wg.Wait()
	for _, v := range got {
		if v != 1 {
			t.Fatalf("got %v, want the one drawing", got)
		}
	}
	if v, _ := d.get(context.Background(), "k", "v1", draw); v != 1 || d.draws.Load() != 1 {
		t.Errorf("the kept drawing: %d, %d drawings", v, d.draws.Load())
	}
	if v, _ := d.get(context.Background(), "k", "v2", draw); v != 2 {
		t.Errorf("another version: %d, want a new drawing", v)
	}
}

// When the request making a drawing goes away before an engine is free, a
// request waiting on it makes it itself; a drawing that ends another way
// gives its waiters its error.
func TestDrawingsLeaderGone(t *testing.T) {
	broken := errors.New("broken")
	for _, c := range []struct {
		err   error
		draws int64
	}{{context.Canceled, 1}, {context.DeadlineExceeded, 1}, {broken, 0}} {
		d := &drawings[string, int]{max: 8}
		dk := drawingKey[string]{"k", ""}
		call := &drawCall[int]{done: make(chan struct{})}
		d.drawing = map[drawingKey[string]]*drawCall[int]{dk: call}
		got := make(chan error, 1)
		go func() {
			_, err := d.get(context.Background(), "k", "", func() (int, time.Duration, error) { return 1, time.Minute, nil })
			got <- err
		}()
		time.Sleep(20 * time.Millisecond) // the request is waiting on call
		d.mu.Lock()
		delete(d.drawing, dk)
		d.mu.Unlock()
		call.err = c.err
		close(call.done)
		if err := <-got; (c.draws == 1 && err != nil) || (c.draws == 0 && err != c.err) {
			t.Errorf("after %v: %v", c.err, err)
		}
		if n := d.draws.Load(); n != c.draws {
			t.Errorf("after %v: %d drawings, want %d", c.err, n, c.draws)
		}
	}
}

// A request that goes away stops waiting.
func TestDrawingsWaiterGone(t *testing.T) {
	d := &drawings[string, int]{max: 8}
	d.drawing = map[drawingKey[string]]*drawCall[int]{{"k", ""}: {done: make(chan struct{})}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := d.get(ctx, "k", "", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}

// A drawing that panics still releases the requests waiting for it, with
// an error, keeps nothing, and leaves nothing behind for the next requests
// to wait on.
func TestDrawingsPanic(t *testing.T) {
	d := &drawings[string, int]{max: 8}
	started := make(chan struct{})
	waiter := make(chan error, 1)
	go func() {
		defer func() {
			if recover() == nil {
				t.Error("the panic didn't reach the request")
			}
		}()
		d.get(context.Background(), "k", "", func() (int, time.Duration, error) {
			close(started)
			time.Sleep(50 * time.Millisecond) // the waiter is waiting
			panic("broken")
		})
	}()
	<-started
	go func() {
		_, err := d.get(context.Background(), "k", "", nil)
		waiter <- err
	}()
	select {
	case err := <-waiter:
		if !errors.Is(err, errDrawStopped) {
			t.Errorf("the waiter got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiter wasn't released")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.drawing) != 0 || len(d.kept) != 0 {
		t.Errorf("left behind: %v %v", d.drawing, d.kept)
	}
}
