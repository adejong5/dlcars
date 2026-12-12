package jsvm

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"modernc.org/quickjs"
)

const script = `var n = 0; function count() { return ++n; } function spin() { for (;;) {} }`

func count(p *Pool) (int, error) {
	var got int
	err := p.Do(func(vm *quickjs.VM) error {
		v, err := vm.Call("count")
		if err != nil {
			return err
		}
		switch n := v.(type) {
		case int:
			got = n
		case int64:
			got = int(n)
		case float64:
			got = int(n)
		}
		return nil
	})
	return got, err
}

// An engine is kept between calls; one a call fails on, or that runs past
// the time limit (ErrTimeout), is replaced with a fresh one.
func TestPool(t *testing.T) {
	p := New("test", script, 1, 200*time.Millisecond, 64<<20)
	defer p.Close()
	for want := 1; want <= 2; want++ {
		if n, err := count(p); err != nil || n != want {
			t.Fatalf("call %d: got %d, %v", want, n, err)
		}
	}
	if err := p.Do(func(*quickjs.VM) error { return errors.New("broken") }); err == nil || errors.Is(err, ErrTimeout) {
		t.Fatalf("an error: %v, want it, not a timeout", err)
	}
	if n, err := count(p); err != nil || n != 1 {
		t.Errorf("after an error: got %d, %v; want a fresh engine", n, err)
	}
	if err := p.Do(func(vm *quickjs.VM) error { _, err := vm.Call("spin"); return err }); !errors.Is(err, ErrTimeout) {
		t.Fatalf("a call past the limit: %v, want ErrTimeout", err)
	}
	if n, err := count(p); err != nil || n != 1 {
		t.Errorf("after the limit: got %d, %v; want a fresh engine", n, err)
	}
}

// A script that doesn't load is an error, every time.
func TestLoadError(t *testing.T) {
	p := New("test", "this is not javascript", 1, time.Second, 64<<20)
	defer p.Close()
	for range 2 {
		if err := p.Do(func(*quickjs.VM) error { return nil }); err == nil {
			t.Fatal("no error")
		}
	}
}

// An engine is replaced after maxCalls calls.
func TestWornEngine(t *testing.T) {
	defer func(n int) { maxCalls = n }(maxCalls)
	maxCalls = 3
	p := New("test", script, 1, time.Second, 64<<20)
	defer p.Close()
	var got []int
	for range 5 {
		n, err := count(p)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, n)
	}
	if want := []int{1, 2, 3, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("counts %v, want %v", got, want)
	}
}

// A request that ends while every engine is busy gives up its place
// instead of waiting; the call that holds the engine runs on.
func TestDoContextGivesUp(t *testing.T) {
	p := New("test", script, 1, time.Second, 64<<20)
	defer p.Close()
	hold, release := make(chan struct{}), make(chan struct{})
	go p.Do(func(*quickjs.VM) error { close(hold); <-release; return nil })
	<-hold
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() { done <- p.DoContext(ctx, func(*quickjs.VM) error { return nil }) }()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("still waiting after its request ended")
	}
	close(release)
	if n, err := count(p); err != nil || n != 1 {
		t.Errorf("the engine after: %d %v", n, err)
	}
}

// A call that allocates without end fails on the engine's memory limit,
// long before its time limit, and the engine is replaced for the next.
func TestMemoryLimit(t *testing.T) {
	p := New("test", script+` function grow() { var a = []; for (;;) a.push('xxxxxxxxxxxxxxxx' + a.length); }`, 1, time.Minute, 8<<20)
	defer p.Close()
	err := p.Do(func(vm *quickjs.VM) error { _, err := vm.Call("grow"); return err })
	if err == nil || !strings.Contains(err.Error(), "out of memory") {
		t.Fatalf("err %v, want out of memory", err)
	}
	if n, err := count(p); err != nil || n != 1 {
		t.Errorf("the next call: %d %v", n, err)
	}
}

// The first engine compiles the script; the engines that replace it load
// the same bytecode, each with fresh state.
func TestBytecode(t *testing.T) {
	p := New("test", script, 1, time.Second, 64<<20)
	defer p.Close()
	if n, err := count(p); err != nil || n != 1 {
		t.Fatalf("got %d, %v", n, err)
	}
	code := p.code
	if len(code) == 0 {
		t.Fatal("the script wasn't compiled")
	}
	if err := p.Do(func(*quickjs.VM) error { return errors.New("broken") }); err == nil || errors.Is(err, ErrTimeout) {
		t.Fatalf("an error: %v, want it, not a timeout", err)
	}
	if n, err := count(p); err != nil || n != 1 {
		t.Errorf("a replacement engine: got %d, %v; want a fresh one", n, err)
	}
	if &p.code[0] != &code[0] {
		t.Error("the script was compiled again")
	}
}

// An engine left unused for idleAfter is closed, and the next call starts
// a fresh one; an engine in steady use is kept.
func TestIdleEngine(t *testing.T) {
	defer func(d time.Duration) { idleAfter = d }(idleAfter)
	idleAfter = 100 * time.Millisecond
	p := New("test", script, 1, time.Second, 64<<20)
	defer p.Close()
	for want := 1; want <= 6; want++ {
		if n, err := count(p); err != nil || n != want {
			t.Fatalf("call %d in steady use: got %d, %v", want, n, err)
		}
		time.Sleep(idleAfter / 3)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(p.slots) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(p.free) != 0 || len(p.slots) != 1 {
		t.Fatalf("after idling: %d free, %d slots; want the engine closed and its slot back", len(p.free), len(p.slots))
	}
	if n, err := count(p); err != nil || n != 1 {
		t.Errorf("after idling: got %d, %v; want a fresh engine", n, err)
	}
}
