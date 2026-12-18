package server

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

const (
	// themeGap is a page's least time between two reloads for its theme
	// or its layout templates (layout.go): a template on a noisy entity
	// that flips back and forth doesn't reload old consoles every few
	// seconds.
	themeGap = 30 * time.Second
)

// themeEngine keeps what following a theme needs: the templates' results
// are the resolver's (tpl).
type themeEngine struct {
	gap time.Duration // themeGap; the tests shorten it
	mu  sync.Mutex
	// last is the last theme each page's followed theme named, by
	// site|page: the page keeps it while the theme names none.
	last map[string]string
	// bad is what's wrong with each followed theme that names no theme
	// now, by site|the line of its setting; logged and shown in the Core
	// once per change.
	bad map[string]site.Problem
	// reloads is the last reload each page was sent for its theme or its
	// layout, by site|page.
	reloads map[string]themeReload
}

type themeReload struct {
	at            time.Time
	theme, layout string
}

// forget drops what the engine keeps of a site, on its reload: its themes'
// problems, and its pages' reloads. Its pages' last themes stay, for while
// a theme names none, unless the site is gone.
func (e *themeEngine) forget(siteName string, gone bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	mine := func(key string) bool { return strings.HasPrefix(key, siteName+"|") }
	maps.DeleteFunc(e.bad, func(k string, _ site.Problem) bool { return mine(k) })
	maps.DeleteFunc(e.reloads, func(k string, _ themeReload) bool { return mine(k) })
	if gone {
		maps.DeleteFunc(e.last, func(k string, _ string) bool { return mine(k) })
	}
}

// forgetPages drops what the engine keeps of the pages of a site that a
// new build changed (re): their reloads, and their themes' problems, at
// their lines in the build before.
func (e *themeEngine) forgetPages(siteName string, re rebuild) {
	if re.all {
		e.forget(siteName, false)
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, p := range re.old.Pages {
		if re.changed(p.Slug) {
			delete(e.reloads, siteName+"|"+p.Slug)
			delete(e.bad, fmt.Sprintf("%s|%d", siteName, p.Theme.Line))
		}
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

// nextPage is the theme and the layout print (layoutPrint) a stream's
// page, drawn under theme and layout, reloads into now: its page's, or
// theme and layout themselves when they are unchanged. When the page was
// sent a reload into others less than the engine's gap ago, they are
// theme and layout, and wait is how long until the page may reload. A
// stream with no page (or one the site no longer has, whose reload is on
// the way) stays.
func (s *Server) nextPage(ctx context.Context, siteName, page, theme, layout string) (nextTheme, nextLayout string, wait time.Duration) {
	if siteName == "" || page == "" {
		return theme, layout, 0
	}
	ix, ok := s.siteIndex(siteName)
	if !ok {
		return theme, layout, 0
	}
	if _, ok := ix.pageBySlug[page]; !ok {
		return theme, layout, 0
	}
	theme = baseTheme(theme)
	now, nowLayout := s.pageTheme(ctx, siteName, page), s.layoutPrint(ix, page)
	if (now == theme && nowLayout == layout) || ctx.Err() != nil {
		return theme, layout, 0
	}
	e := &s.themes
	e.mu.Lock()
	defer e.mu.Unlock()
	key, at := siteName+"|"+page, time.Now()
	// The page's other streams reloading into the same go too.
	if last := e.reloads[key]; last.theme != now || last.layout != nowLayout {
		if wait := last.at.Add(e.gap).Sub(at); wait > 0 {
			return theme, layout, wait
		}
		if e.reloads == nil {
			e.reloads = map[string]themeReload{}
		}
		e.reloads[key] = themeReload{at: at, theme: now, layout: nowLayout}
	}
	return now, nowLayout, 0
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
	case !t.Template.IsZero():
		st, ok := s.tpl.Get(ctx, tpl.ID(t.Template))
		if ctx.Err() != nil {
			return s.cfg.Theme // the request has gone
		}
		v = st.State
		if e := tpl.Error(st); e != "" {
			err = errors.New(e)
		} else if !ok {
			err = errors.New("the template hasn't run")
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
	case err == nil && name != "":
		theme = baseTheme(name)
	case err == nil && v == "" && !t.Template.IsZero():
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

// themeFollows are the states a theme follows: its entity, or its
// template's result.
func themeFollows(t site.Theme) []string {
	switch {
	case t.Entity != "":
		return []string{t.Entity}
	case !t.Template.IsZero():
		return []string{tpl.ID(t.Template)}
	}
	return nil
}

// siteTemplates are a site's templates, for the resolver.
func siteTemplates(st *site.Site) []site.Template { return st.Templates() }
