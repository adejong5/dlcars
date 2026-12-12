package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adejong5/dlcars/internal/jsvm"
	"github.com/adejong5/dlcars/internal/site"
	"modernc.org/quickjs"
)

// themeScript runs a theme's [[[ … ]]] template as LCARdS runs its cards'
// JavaScript templates, with hass and states, and returns its result as a
// string ("" for none).
const themeScript = `globalThis.dlcarsTheme = function (json) {
  var a = JSON.parse(json);
  var hass = { states: a.states };
  var v = new Function('hass', 'states', 'Math', 'String', 'Number', 'Boolean', 'parseFloat', 'parseInt', 'Array', 'Object', 'Date', a.code)
    (hass, a.states, Math, String, Number, Boolean, parseFloat, parseInt, Array, Object, Date);
  return v == null ? '' : String(v);
};`

const (
	// themeGap is a page's least time between two theme reloads: a
	// template on a noisy entity that flips back and forth doesn't
	// reload old consoles every few seconds.
	themeGap = 30 * time.Second
	// themeRest is how long a template that ran past its time limit isn't
	// run again, whatever its states do; its pages have the default theme
	// meanwhile.
	themeRest = time.Minute
)

// themeEngine runs themes' templates (one engine, small, as a template only
// picks a name) and keeps what following a theme needs.
type themeEngine struct {
	once sync.Once
	pool *jsvm.Pool
	gap  time.Duration // themeGap; the tests shorten it
	made atomic.Int64  // runs made (the tests count them)
	mu   sync.Mutex
	// runs is each template's last run, or the one under way, by
	// site|template.
	runs map[string]*themeRun
	// logged is the last unusable value each theme gave, by its owner
	// (site|page), so it's logged once per change.
	logged map[string]string
	// reloads is the last theme reload each page was sent, by site|page.
	reloads map[string]themeReload
}

// themeRun is a template's run on its states (stamp). Requests that find it
// under way wait for it rather than run the template again.
type themeRun struct {
	stamp string
	done  chan struct{} // closed once name, err and ended are set
	name  string
	err   error
	ended time.Time
}

type themeReload struct {
	at    time.Time
	theme string
}

// resting reports whether r ran past its time limit less than themeRest
// ago. e.mu is held.
func (r *themeRun) resting(now time.Time) bool {
	return !r.ended.IsZero() && errors.Is(r.err, jsvm.ErrTimeout) && now.Sub(r.ended) < themeRest
}

// forget drops what the engine keeps of a site, on its reload: its
// templates' runs, the values it logged, and its pages' reloads.
func (e *themeEngine) forget(siteName string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	mine := func(key string) bool { return strings.HasPrefix(key, siteName+"|") }
	for k := range e.runs {
		if mine(k) {
			delete(e.runs, k)
		}
	}
	for k := range e.logged {
		if mine(k) {
			delete(e.logged, k)
		}
	}
	for k := range e.reloads {
		if mine(k) {
			delete(e.reloads, k)
		}
	}
}

// pageTheme is the theme a site's page shows: its own, its site's, or the
// server's default, with an entity's state or a template's result worked out
// now. An entity or template that names no theme gives the default. A page
// or site that doesn't exist (the component demo's chart) has the default.
func (s *Server) pageTheme(ctx context.Context, siteName, slug string) string {
	ix, ok := s.siteIndex(siteName)
	if !ok {
		return s.cfg.Theme
	}
	p, ok := ix.pageBySlug[slug]
	if !ok {
		return s.themeOf(ctx, siteName, "", ix.site.Theme)
	}
	return s.themeOf(ctx, siteName, slug, p.Theme)
}

// nextTheme is the theme a stream's page, drawn under theme, reloads into
// now: its page's theme, or theme itself when that is unchanged. When the
// page was sent a reload into another theme less than the engine's gap
// ago, it is theme, and wait is how long until the page may reload. A
// stream with no page (or one the site no longer has, whose reload is on
// the way) stays.
func (s *Server) nextTheme(ctx context.Context, siteName, page, theme string) (next string, wait time.Duration) {
	if siteName == "" || page == "" {
		return theme, 0
	}
	ix, ok := s.siteIndex(siteName)
	if !ok {
		return theme, 0
	}
	if _, ok := ix.pageBySlug[page]; !ok {
		return theme, 0
	}
	now := s.pageTheme(ctx, siteName, page)
	if now == theme || ctx.Err() != nil {
		return theme, 0
	}
	e := &s.themes
	e.mu.Lock()
	defer e.mu.Unlock()
	key, at := siteName+"|"+page, time.Now()
	// The page's other streams reloading into the same theme go too.
	if last := e.reloads[key]; last.theme != now {
		if wait := last.at.Add(e.gap).Sub(at); wait > 0 {
			return theme, wait
		}
		if e.reloads == nil {
			e.reloads = map[string]themeReload{}
		}
		e.reloads[key] = themeReload{at: at, theme: now}
	}
	return now, 0
}

// themeOf works out a theme for its owner (site and page slug, for the log).
func (s *Server) themeOf(ctx context.Context, siteName, slug string, t site.Theme) string {
	var v string
	var err error
	switch {
	case t.Name != "":
		return t.Name
	case t.Entity != "":
		st, ok := s.src.State(t.Entity)
		if !ok {
			err = fmt.Errorf("%s has no state", t.Entity)
		}
		v = st.State
	case t.Template != "":
		v, err = s.runThemeTemplate(ctx, siteName, t)
		if ctx.Err() != nil {
			return s.cfg.Theme // the request has gone
		}
	default:
		return s.cfg.Theme
	}
	name := site.ThemeName(v)
	owner := siteName + "|" + slug
	s.themes.mu.Lock()
	defer s.themes.mu.Unlock()
	if name != "" || err == nil && v == "" {
		delete(s.themes.logged, owner)
		if name != "" {
			return name
		}
		return s.cfg.Theme
	}
	what := v
	if err != nil {
		what = err.Error()
	}
	if s.themes.logged[owner] != what {
		if s.themes.logged == nil {
			s.themes.logged = map[string]string{}
		}
		s.themes.logged[owner] = what
		args := []any{"site", siteName}
		if slug != "" {
			args = append(args, "page", slug)
		}
		if err != nil {
			s.log.Warn("theme: using the default theme", append(args, "err", err)...)
		} else {
			s.log.Warn("theme: not a theme's name; using the default theme", append(args, "value", v)...)
		}
	}
	return s.cfg.Theme
}

// runThemeTemplate gives a site's theme template's result on the states it
// reads: the last run's, when they are as they were, else a new run's.
// Requests that come while a run on the same states is under way wait for
// it. A template that ran past its time limit gives that error, without
// running, for themeRest.
func (s *Server) runThemeTemplate(ctx context.Context, siteName string, t site.Theme) (string, error) {
	key, stamp := siteName+"|"+t.Template, s.themeStamp(t.Reads)
	e := &s.themes
	for {
		e.mu.Lock()
		r := e.runs[key]
		if r == nil || r.stamp != stamp && !r.resting(time.Now()) {
			r = &themeRun{stamp: stamp, done: make(chan struct{})}
			if e.runs == nil {
				e.runs = map[string]*themeRun{}
			}
			e.runs[key] = r
			e.mu.Unlock()
			s.runTheme(ctx, key, r, t)
			return r.name, r.err
		}
		e.mu.Unlock()
		select {
		case <-r.done:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		// The request running it went away while it waited for the
		// engine: this one runs it.
		if (errors.Is(r.err, context.Canceled) || errors.Is(r.err, context.DeadlineExceeded)) && ctx.Err() == nil {
			continue
		}
		return r.name, r.err
	}
}

// runTheme runs r, the run of template t kept under key, and releases the
// requests waiting for it. A run that its request gave up before it began
// isn't kept.
func (s *Server) runTheme(ctx context.Context, key string, r *themeRun, t site.Theme) {
	var name string
	err := errors.New("theme template: stopped")
	defer func() {
		e := &s.themes
		e.mu.Lock()
		r.name, r.err, r.ended = name, err, time.Now()
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			if e.runs[key] == r {
				delete(e.runs, key)
			}
		}
		e.mu.Unlock()
		close(r.done)
	}()
	states := map[string]any{}
	for _, id := range t.Reads {
		if st, ok := s.src.State(id); ok {
			states[id] = st
		}
	}
	in, jerr := json.Marshal(map[string]any{"code": t.Template, "states": states})
	if jerr != nil {
		err = jerr
		return
	}
	s.themes.made.Add(1)
	s.themes.once.Do(func() {
		s.themes.pool = jsvm.New("theme", themeScript, 1, time.Second, 16<<20)
	})
	err = s.themes.pool.DoContext(ctx, func(vm *quickjs.VM) error {
		v, err := vm.Call("dlcarsTheme", string(in))
		if err != nil {
			return fmt.Errorf("theme template: %w", err)
		}
		name, _ = v.(string)
		return nil
	})
}

// themeStamp is the states of the entities a template reads, each with
// when it was last updated: an attribute's change moves it too.
func (s *Server) themeStamp(reads []string) string {
	var b strings.Builder
	for _, id := range reads {
		st, _ := s.src.State(id)
		b.WriteString(id)
		b.WriteByte('=')
		b.WriteString(st.State)
		b.WriteByte('@')
		b.WriteString(st.LastUpdated.UTC().Format(time.RFC3339Nano))
		b.WriteByte('\n')
	}
	return b.String()
}
