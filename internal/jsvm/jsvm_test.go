package jsvm

import (
	"errors"
	"slices"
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
// the time limit, is replaced with a fresh one.
func TestPool(t *testing.T) {
	p := New("test", script, 1, 200*time.Millisecond)
	defer p.Close()
	for want := 1; want <= 2; want++ {
		if n, err := count(p); err != nil || n != want {
			t.Fatalf("call %d: got %d, %v", want, n, err)
		}
	}
	if err := p.Do(func(*quickjs.VM) error { return errors.New("broken") }); err == nil {
		t.Fatal("no error")
	}
	if n, err := count(p); err != nil || n != 1 {
		t.Errorf("after an error: got %d, %v; want a fresh engine", n, err)
	}
	if err := p.Do(func(vm *quickjs.VM) error { _, err := vm.Call("spin"); return err }); err == nil {
		t.Fatal("no error from a call past the limit")
	}
	if n, err := count(p); err != nil || n != 1 {
		t.Errorf("after the limit: got %d, %v; want a fresh engine", n, err)
	}
}

// A script that doesn't load is an error, every time.
func TestLoadError(t *testing.T) {
	p := New("test", "this is not javascript", 1, time.Second)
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
	p := New("test", script, 1, time.Second)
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
