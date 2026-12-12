package server

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sync"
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

// themeEngine runs themes' templates: one engine, small, as a template only
// picks a name.
type themeEngine struct {
	once sync.Once
	pool *jsvm.Pool
	mu   sync.Mutex
	kept map[string]themeResult // by template: the last result, with the states it was run on
	// logged is the last unusable value each theme gave, by its owner
	// (site|page), so it's logged once per change.
	logged map[string]string
}

type themeResult struct {
	print [32]byte
	name  string
	err   error
}

// pageTheme is the theme a site's page shows: its own, its site's, or the
// server's default, with an entity's state or a template's result worked out
// now. An entity or template that names no theme gives the default. A page
// or site that doesn't exist (the component demo's chart) has the default.
func (s *Server) pageTheme(siteName, slug string) string {
	ix, ok := s.siteIndex(siteName)
	if !ok {
		return s.cfg.Theme
	}
	p, ok := ix.pageBySlug[slug]
	if !ok {
		return s.themeOf(siteName, "", ix.site.Theme)
	}
	return s.themeOf(siteName, slug, p.Theme)
}

// themeMoved reports whether a site's page drawn under theme would now be
// drawn under another. A stream with no page (or one the site no longer
// has, whose reload is on the way) has nothing to move.
func (s *Server) themeMoved(siteName, page, theme string) bool {
	if siteName == "" || page == "" {
		return false
	}
	ix, ok := s.siteIndex(siteName)
	if !ok {
		return false
	}
	if _, ok := ix.pageBySlug[page]; !ok {
		return false
	}
	return s.pageTheme(siteName, page) != theme
}

// themeOf works out a theme for its owner (site and page slug, for the log).
func (s *Server) themeOf(siteName, slug string, t site.Theme) string {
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
		v, err = s.runThemeTemplate(t)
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

// runThemeTemplate runs a theme's template on the states it reads, or gives
// the result of the last run on the same states.
func (s *Server) runThemeTemplate(t site.Theme) (string, error) {
	states := map[string]any{}
	for _, id := range t.Reads {
		if st, ok := s.src.State(id); ok {
			states[id] = st
		}
	}
	in, err := json.Marshal(map[string]any{"code": t.Template, "states": states})
	if err != nil {
		return "", err
	}
	print := sha256.Sum256(in)
	s.themes.mu.Lock()
	if r, ok := s.themes.kept[t.Template]; ok && r.print == print {
		s.themes.mu.Unlock()
		return r.name, r.err
	}
	s.themes.mu.Unlock()
	s.themes.once.Do(func() {
		s.themes.pool = jsvm.New("theme", themeScript, 1, time.Second, 16<<20)
	})
	var out string
	err = s.themes.pool.Do(func(vm *quickjs.VM) error {
		v, err := vm.Call("dlcarsTheme", string(in))
		if err != nil {
			return fmt.Errorf("theme template: %w", err)
		}
		out, _ = v.(string)
		return nil
	})
	s.themes.mu.Lock()
	if s.themes.kept == nil {
		s.themes.kept = map[string]themeResult{}
	}
	s.themes.kept[t.Template] = themeResult{print: print, name: out, err: err}
	s.themes.mu.Unlock()
	return out, err
}
