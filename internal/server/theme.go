package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adejong5/dlcars/internal/jsvm"
	"github.com/adejong5/dlcars/internal/render"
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
	// last is the last theme each page's followed theme named, by
	// site|page: the page keeps it while the theme names none.
	last map[string]string
	// bad is what's wrong with each followed theme that names no theme
	// now, by site|the line of its setting; logged and shown in the Core
	// once per change.
	bad map[string]site.Problem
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
// templates' runs, its themes' problems, and its pages' reloads. Its pages'
// last themes stay, for while a theme names none, unless the site is gone.
func (e *themeEngine) forget(siteName string, gone bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	mine := func(key string) bool { return strings.HasPrefix(key, siteName+"|") }
	maps.DeleteFunc(e.runs, func(k string, _ *themeRun) bool { return mine(k) })
	maps.DeleteFunc(e.bad, func(k string, _ site.Problem) bool { return mine(k) })
	maps.DeleteFunc(e.reloads, func(k string, _ themeReload) bool { return mine(k) })
	if gone {
		maps.DeleteFunc(e.last, func(k string, _ string) bool { return mine(k) })
	}
}

// baseTheme gives the base theme its one name, "", as THEME has it, so
// classic and "" are the same theme to compare and to key drawings by.
func baseTheme(name string) string {
	if name == render.BaseTheme {
		return ""
	}
	return name
}

// pageTheme is the theme a site's page shows: its own, its site's, or the
// server's default, with an entity's state or a template's result worked out
// now (themeOf). A page the site doesn't have (the component demo's chart)
// has the site's theme; a site that doesn't exist, the default.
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
	theme = baseTheme(theme)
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

// themeOf works out a theme for its owner, a site's page (slug; "" for a
// page the site doesn't have). A followed theme that names no theme (a
// state such as unavailable, a typo, a template's error) leaves the page
// the theme it last named, or the default when it has named none since the
// server started; the Core shows the problem until it names one again. A
// template that returns nothing gives the default.
func (s *Server) themeOf(ctx context.Context, siteName, slug string, t site.Theme) string {
	var v string
	var err error
	switch {
	case t.Name != "":
		return baseTheme(t.Name)
	case t.Entity != "":
		st, ok := s.src.State(t.Entity)
		if !ok {
			err = fmt.Errorf("%s is not in Home Assistant", t.Entity)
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
	owner, setting := siteName+"|"+slug, fmt.Sprintf("%s|%d", siteName, t.Line)
	e := &s.themes
	e.mu.Lock()
	var theme string
	var problem site.Problem
	switch {
	case name != "":
		theme = baseTheme(name)
	case err == nil && v == "" && t.Template != "":
		theme = s.cfg.Theme
	default:
		problem = site.Problem{Line: t.Line, Msg: themeProblem(t, v, err)}
		var ok bool
		if theme, ok = e.last[owner]; !ok {
			theme = s.cfg.Theme
		}
	}
	if problem.Msg == "" {
		if e.last == nil {
			e.last = map[string]string{}
		}
		e.last[owner] = theme
	}
	changed := e.bad[setting] != problem
	if changed {
		if problem.Msg == "" {
			delete(e.bad, setting)
		} else {
			if e.bad == nil {
				e.bad = map[string]site.Problem{}
			}
			e.bad[setting] = problem
		}
	}
	e.mu.Unlock()
	if changed {
		if problem.Msg != "" {
			s.log.Warn("theme: names no theme; its pages keep the theme they have", "site", siteName, "line", t.Line, "problem", problem.Msg)
		}
		s.showThemeProblems(siteName)
	}
	return theme
}

// themeProblem says what's wrong with a followed theme's value v (or its
// error), for the Core and the log.
func themeProblem(t site.Theme, v string, err error) string {
	const keep = "its pages keep the theme they have until it names one. The themes are "
	themes := strings.Join(render.Themes(), ", ")
	switch {
	case t.Entity != "" && err != nil:
		return fmt.Sprintf("theme: %s: %s", err, keep+themes)
	case t.Entity != "":
		return fmt.Sprintf("theme: %s is %q, not a theme's name: %s", t.Entity, v, keep+themes)
	case err != nil:
		return fmt.Sprintf("theme: the template failed (%s): %s", err, keep+themes)
	default:
		return fmt.Sprintf("theme: the template gave %q, not a theme's name: %s", v, keep+themes)
	}
}

// showThemeProblems shows the problems of a site's followed themes in the
// Core, with its file's own.
func (s *Server) showThemeProblems(siteName string) {
	var ps []site.Problem
	s.themes.mu.Lock()
	for k, p := range s.themes.bad {
		if strings.HasPrefix(k, siteName+"|") {
			ps = append(ps, p)
		}
	}
	s.themes.mu.Unlock()
	sort.Slice(ps, func(i, j int) bool { return ps[i].Line < ps[j].Line })
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, ok := s.sites[siteName]
	if !ok {
		return
	}
	w := site.Format(sl.status.Path, "", ps)
	if slices.Equal(w, sl.themeWarnings) {
		return
	}
	sl.themeWarnings = w
	sl.joinWarnings()
	s.signalStatus()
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
