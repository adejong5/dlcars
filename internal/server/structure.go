package server

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// Structural templates (#85, decision 1c): a site whose file has templates
// in settings that take none otherwise (site.Structure) is built from
// their results, and built again when one changes, as when its file does:
// its pages reload. It has no pages until every one has a result; a page
// asked for meanwhile waits for them a moment (firstResults). A build
// that fails keeps the last good site, and the Core shows its problems.
// Builds keep the gap a page's reloads keep (themeGap): a result that
// changes again within it builds the site once it ends.

// structures are the sites built from structural templates, by name.
type structures struct {
	mu    sync.Mutex
	sites map[string]*structSite
}

// structSite is a site built from structural templates.
type structSite struct {
	path string
	x    *site.Structure
	ids  []string // its templates' results, in x.Templates' order
	stop chan struct{}
	// tried is closed once the site is first built, or a build fails, or
	// a template fails, or a moment (firstResults) after the load: a page
	// asked for waits for it, and no longer.
	tried     chan struct{}
	triedOnce sync.Once
}

// setStructure serves a site from its structural templates: it runs them,
// with the templates of the site last built from them (none yet), and
// builds the site once they have results.
func (s *Server) setStructure(name, path string, x *site.Structure) {
	ss := &structSite{path: path, x: x, stop: make(chan struct{}), tried: make(chan struct{})}
	for _, t := range x.Templates {
		ss.ids = append(ss.ids, tpl.ID(t))
	}
	s.stopStructure(name)
	s.structs.mu.Lock()
	if s.structs.sites == nil {
		s.structs.sites = map[string]*structSite{}
	}
	s.structs.sites[name] = ss
	s.structs.mu.Unlock()

	var lines []string
	for _, t := range x.Templates {
		lines = append(lines, fmt.Sprint(t.Line))
	}
	// The site last built (from the file before) keeps serving meanwhile,
	// with its templates.
	run := x.Templates
	if ix, ok := s.siteIndex(name); ok {
		run = append(siteTemplates(ix.site), run...)
	}
	s.tpl.SetSite(name, run)
	s.mu.Lock()
	sl := s.slot(name, path)
	sl.status.Path = path
	sl.status.Errors = []string{fmt.Sprintf("%s: waiting for the results of its structural templates (line %s): the site is built from them", path, strings.Join(lines, ", "))}
	s.signalStatus()
	s.mu.Unlock()
	go s.followStructure(name, ss)
	// Pages wait for the first results a moment after the load, and no
	// longer: without Home Assistant, they are answered at once.
	time.AfterFunc(firstResults, ss.settle)
}

// stopStructure stops building site name from structural templates: its
// file has none now, or is gone.
func (s *Server) stopStructure(name string) {
	s.structs.mu.Lock()
	defer s.structs.mu.Unlock()
	if ss, ok := s.structs.sites[name]; ok {
		close(ss.stop)
		delete(s.structs.sites, name)
	}
}

// structure is site name's structure, if it is built from one.
func (s *Server) structure(name string) (*structSite, bool) {
	s.structs.mu.Lock()
	defer s.structs.mu.Unlock()
	ss, ok := s.structs.sites[name]
	return ss, ok
}

// followStructure builds site name when its structural templates all have
// results, and again when one changes, at most once a gap.
func (s *Server) followStructure(name string, ss *structSite) {
	want := map[string]bool{}
	for _, id := range ss.ids {
		want[id] = true
	}
	changes, cancel := s.src.Subscribe(func(id string) bool { return want[id] })
	defer cancel()
	var last []string
	var at time.Time
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	for {
		changes.Take()
		results, ok, failed := s.structureResults(ss)
		if failed != nil {
			// The last good build keeps serving; the Core says why the
			// site isn't built again.
			s.SetSiteError(name, ss.path, failed)
			ss.settle()
		}
		switch {
		case !ok, slices.Equal(results, last):
		case time.Since(at) < s.themes.gap:
			timer.Reset(s.themes.gap - time.Since(at))
		default:
			last, at = results, time.Now()
			s.buildStructure(name, ss, results)
		}
		select {
		case <-ss.stop:
			return
		case <-changes.C:
		case <-timer.C:
		}
	}
}

// structureResults are the results of a site's structural templates, or
// false while one has none; failed are the errors of those that failed.
func (s *Server) structureResults(ss *structSite) (out []string, ok bool, failed error) {
	out, ok = make([]string, len(ss.ids)), true
	errs := &site.Errors{File: ss.path}
	for i, id := range ss.ids {
		st, has := s.src.State(id)
		switch {
		case !has:
			ok = false
		case tpl.Error(st) != "":
			ok = false
			errs.Problems = append(errs.Problems, site.Problem{Line: ss.x.Templates[i].Line,
				Msg: "the structural template failed, so the site isn't built from it: " + tpl.Error(st)})
		default:
			out[i] = st.State
		}
	}
	if len(errs.Problems) > 0 {
		return nil, false, errs
	}
	if !ok {
		return nil, false, nil
	}
	return out, true, nil
}

// settle ends the wait of the pages asked for (awaitStructure): the site
// is built, or the Core says why it isn't.
func (ss *structSite) settle() {
	ss.triedOnce.Do(func() { close(ss.tried) })
}

// buildStructure builds site name from its structural templates' results
// and serves it, or keeps the last good one and shows why.
func (s *Server) buildStructure(name string, ss *structSite, results []string) {
	st, err := ss.x.Build(results)
	select {
	case <-ss.stop:
		return // its file changed meanwhile
	default:
	}
	if err != nil {
		s.log.Warn("site not built from its structural templates' results; its last good build keeps serving", "site", name, "err", err)
		s.SetSiteError(name, ss.path, err)
		ss.settle()
		return
	}
	s.log.Info("site built from its structural templates' results", "site", name, "pages", len(st.Pages))
	s.serveSite(name, ss.path, st, ss.x.Templates)
	if s.OnBuild != nil {
		s.OnBuild(name, ss.path, st)
	} else {
		s.SetSiteWarnings(name, site.Format(ss.path, "", st.Warnings))
	}
	ss.settle()
}

// awaitStructure waits for site name's first build from its structural
// templates, if it has them and no build serves yet, until a moment
// (firstResults) after the load. A build from the file before keeps
// serving without a wait, and once a build or a template has failed,
// nothing waits.
func (s *Server) awaitStructure(name string) {
	ss, ok := s.structure(name)
	if !ok {
		return
	}
	if ix, ok := s.siteIndex(name); ok && ix.site != emptySite {
		return
	}
	<-ss.tried
}
