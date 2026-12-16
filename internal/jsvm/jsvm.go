// Package jsvm keeps a few JavaScript engines, each with a script loaded,
// for the drawings the server makes with JavaScript: charts
// (internal/echarts) and sliders (internal/slider). The engine is QuickJS,
// compiled to Go (modernc.org/quickjs), so the binary needs no cgo.
package jsvm

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"modernc.org/quickjs"
	"modernc.org/quickjs/intl"
)

// Pool runs up to n engines. Each is started when first needed. The first
// compiles the script to QuickJS bytecode, a few hundred milliseconds for a
// megabyte or two; every engine then loads that bytecode, in a fraction of
// the time, and takes some tens of megabytes. One engine runs one
// call at a time, and is replaced after maxCalls of them: QuickJS keeps a
// little of what each call made (a few kilobytes), which would otherwise add
// up over weeks. An engine left unused for idleAfter is closed, giving its
// memory back until the next call starts one again.
type Pool struct {
	name    string // for errors
	script  string
	free    chan *engine
	slots   chan struct{} // engines that may still be started
	timeout time.Duration
	memory  uintptr // the most an engine may allocate, in bytes
	// setup runs on each engine once its script is loaded: Go functions
	// the script calls (Setup).
	setup func(*quickjs.VM) error

	codeMu sync.Mutex
	code   []byte // the script compiled, once an engine has compiled it

	idleMu sync.Mutex
	idle   *time.Timer // set while an engine is free: closes those left unused
}

// maxCalls is how many calls an engine runs before it is replaced.
var maxCalls = 1000

// idleAfter is how long an engine may go unused before it is closed.
var idleAfter = 10 * time.Minute

type engine struct {
	vm    *quickjs.VM
	calls int
	used  time.Time // when its last call ended
}

// New returns a pool of up to n engines that run script, each call
// interrupted after timeout, and each engine allowed memory bytes: past
// them a call fails with an out-of-memory error and the engine is
// replaced. QuickJS's own limit on call depth stops runaway recursion the
// same way. name starts its errors.
func New(name, script string, n int, timeout time.Duration, memory uintptr) *Pool {
	p := &Pool{name: name, script: script, free: make(chan *engine, n), slots: make(chan struct{}, n), timeout: timeout, memory: memory}
	for range n {
		p.slots <- struct{}{}
	}
	return p
}

// Setup gives each engine the pool starts the Go functions its script
// calls (quickjs.VM's RegisterHostFunc), once the script is loaded. Call it
// before the pool's first call.
func (p *Pool) Setup(f func(*quickjs.VM) error) { p.setup = f }

// ErrTimeout is matched (errors.Is) by the error of a call that ran past
// the pool's time limit.
var ErrTimeout = errors.New("ran past the time limit")

// timedOut is a call's error that ran past the time limit: it reads as the
// engine's own, and matches ErrTimeout.
type timedOut struct{ err error }

func (t timedOut) Error() string   { return t.err.Error() }
func (t timedOut) Unwrap() []error { return []error{t.err, ErrTimeout} }

// Do runs f on an engine. An engine that f fails on, or that runs past the
// time limit, is replaced.
func (p *Pool) Do(f func(*quickjs.VM) error) error {
	return p.DoContext(context.Background(), f)
}

// DoContext is Do for a request: while every engine is busy it waits for
// one only until ctx ends, so a browser that has gone away gives up its
// place. A call already running finishes: stopping it would cost a new
// engine.
func (p *Pool) DoContext(ctx context.Context, f func(*quickjs.VM) error) error {
	e, err := p.acquire(ctx)
	if err != nil {
		return err
	}
	timer := time.AfterFunc(p.timeout, e.vm.Interrupt)
	err = p.run(e.vm, f)
	e.calls++
	interrupted := !timer.Stop()
	if interrupted && err != nil {
		err = timedOut{err}
	}
	if interrupted || err != nil || e.calls >= maxCalls {
		p.discard(e) // interrupted, failed or worn: start afresh next time
	} else {
		p.release(e)
	}
	return err
}

// release makes e free for the next call, and sees that it is closed if
// none comes within idleAfter.
func (p *Pool) release(e *engine) {
	e.used = time.Now()
	p.free <- e
	p.idleMu.Lock()
	defer p.idleMu.Unlock()
	if p.idle == nil {
		p.idle = time.AfterFunc(idleAfter, p.closeIdle)
	}
}

// closeIdle closes the free engines unused for idleAfter, and looks again
// when the next of the others will have been. The others go back to the
// free list before any is closed, so a call doesn't wait on the closing.
func (p *Pool) closeIdle() {
	p.idleMu.Lock()
	defer p.idleMu.Unlock()
	var stale []*engine
	var next time.Duration
	for n := len(p.free); n > 0; n-- {
		var e *engine
		select {
		case e = <-p.free:
		default: // taken by a call meanwhile
		}
		if e == nil {
			break
		}
		unused := time.Since(e.used)
		if unused >= idleAfter {
			stale = append(stale, e)
			continue
		}
		if wait := idleAfter - unused; next == 0 || wait < next {
			next = wait
		}
		p.free <- e
	}
	for _, e := range stale {
		p.discard(e)
	}
	if next > 0 {
		p.idle.Reset(next)
	} else {
		p.idle = nil
	}
}

// run calls f; a panic in the engine is an error.
func (p *Pool) run(vm *quickjs.VM, f func(*quickjs.VM) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s: %v", p.name, r)
		}
	}()
	return f(vm)
}

func (p *Pool) acquire(ctx context.Context) (*engine, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case e := <-p.free:
		return e, nil
	default:
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case e := <-p.free:
		return e, nil
	case <-p.slots:
		vm, err := p.start()
		if err != nil {
			p.slots <- struct{}{}
			return nil, err
		}
		return &engine{vm: vm}, nil
	}
}

func (p *Pool) discard(e *engine) {
	func() {
		defer func() { _ = recover() }() // a broken engine may panic as it closes
		e.vm.Close()
	}()
	p.slots <- struct{}{}
}

// Close stops the engines not in use.
func (p *Pool) Close() {
	for {
		select {
		case e := <-p.free:
			p.discard(e)
		default:
			return
		}
	}
}

// start makes an engine with the script loaded: from its bytecode, which
// the first engine to start compiles. A script that doesn't compile is
// evaluated from source, which reports its error.
func (p *Pool) start() (vm *quickjs.VM, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%s: start: %v", p.name, r)
		}
	}()
	vm, err = quickjs.NewVM()
	if err != nil {
		return nil, err
	}
	vm.SetMemoryLimit(p.memory)
	if err := intl.Register(vm); err != nil {
		vm.Close()
		return nil, err
	}
	if code := p.compiled(vm); code != nil {
		_, err = vm.EvalBytecode(code)
	} else {
		_, err = vm.Eval(p.script, quickjs.EvalGlobal)
	}
	if err != nil {
		vm.Close()
		return nil, fmt.Errorf("%s: load: %w", p.name, err)
	}
	if p.setup != nil {
		if err := p.setup(vm); err != nil {
			vm.Close()
			return nil, fmt.Errorf("%s: setup: %w", p.name, err)
		}
	}
	return vm, nil
}

// compiled returns the script's bytecode, compiling it on vm the first
// time; nil if it doesn't compile.
func (p *Pool) compiled(vm *quickjs.VM) []byte {
	p.codeMu.Lock()
	defer p.codeMu.Unlock()
	if p.code == nil {
		p.code, _ = vm.Compile(p.script, quickjs.EvalGlobal)
	}
	return p.code
}
