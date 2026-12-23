package server

import (
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"sync/atomic"

	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// Sites (decisions/0020): the server serves every site file SITE names, each
// at /<site>/<page>. A paired console belongs to one site and shows one page
// of it at a time; the server remembers which, and the admin can move it.

// siteSlot is one of the served sites: its current index, swapped whole on
// a reload, and its file's state (guarded by Server.mu).
type siteSlot struct {
	name string
	ix   *index
	// live is ix, for what reads it without mu: a stream's filter, which
	// outlives the builds that don't change its page.
	live   atomic.Pointer[index]
	status siteStatus
	// status.Warnings are these together (joinWarnings): the site file's
	// and its entities' (SetSiteWarnings), its /local/ images' (local.go),
	// its followed themes' (theme.go), and its other templates' that fail.
	fileWarnings, imageWarnings, themeWarnings, tplWarnings []string
}

// joinWarnings sets status.Warnings from the slot's warnings. Server.mu is
// held.
func (sl *siteSlot) joinWarnings() {
	sl.status.Warnings = slices.Concat(sl.fileWarnings, sl.imageWarnings, sl.themeWarnings, sl.tplWarnings)
}

// siteStatus is a site file's state as /healthz and the Core report it.
type siteStatus struct {
	Name     string   `json:"name"`
	Path     string   `json:"path"`
	Pages    int      `json:"pages"`
	Errors   []string `json:"errors,omitempty"`   // the last load's problems; the previous good site still serves
	Warnings []string `json:"warnings,omitempty"` // the file's own, entity mismatches with Home Assistant (live mode), followed themes that name no theme, and templates that fail
}

// SetSite serves st as the site name, read from path, and tells its open
// pages to reload, since their elements may have changed. A site with
// structural templates is built from their results (structure.go).
func (s *Server) SetSite(name, path string, st *site.Site) {
	if st.Structure != nil {
		s.setStructure(name, path, st.Structure)
		return
	}
	s.stopStructure(name)
	s.serveSite(name, path, st, nil)
}

// serveSite serves st as the site name, with structural, the structural
// templates it was built from, run with its own.
func (s *Server) serveSite(name, path string, st *site.Site, structural []site.Template) {
	if h, ok := s.ha.(ha.RangeHinter); ok {
		hintRanges(h, st)
	}
	ix := newIndex(st)
	// Only the pages the new build changed reload, and forget what was
	// kept of them; the others carry on as they are.
	re := s.rebuilt(name, st)
	s.forgetCharts(name, st, re.gone)
	s.themes.forgetPages(name, re)
	s.tpl.SetSite(name, append(siteTemplates(st), structural...))
	s.fc.SetSite(name, st.WeatherEntities())
	s.clouds.SetSite(name, cloudWidth(st.WeatherShown()))
	s.sliderReads.forget(name, re.gone)
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slot(name, path)
	sl.ix = ix
	sl.live.Store(ix)
	sl.status.Path, sl.status.Pages, sl.status.Errors = path, len(st.Pages), nil
	sl.themeWarnings = nil // their lines may have moved: the pages find them again
	sl.joinWarnings()
	s.signalPages(name, re)
	s.fields.forget(ix.fieldIDs, re) // their owners may have moved: the pages find them again
	go s.showTemplateProblems(name)
	if len(ix.locals) > 0 {
		s.wantLocal()
	}
}

// SetSiteError records why the site's file failed to load: the version
// before it keeps serving, or no pages if none loaded.
func (s *Server) SetSiteError(name, path string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl := s.slot(name, path)
	sl.status.Errors = strings.Split(err.Error(), "\n")
	s.signalStatus()
}

// SetSiteWarnings records the site's warnings.
func (s *Server) SetSiteWarnings(name string, w []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sl, ok := s.sites[name]; ok {
		sl.fileWarnings = w
		sl.joinWarnings()
		s.signalStatus()
	}
}

// RemoveSite stops serving a site whose file is gone. Its open pages reload
// and find it gone.
func (s *Server) RemoveSite(name string) {
	s.stopStructure(name)
	s.forgetCharts(name, nil, nil)
	s.themes.forget(name, true)
	s.tpl.SetSite(name, nil)
	s.fc.SetSite(name, nil)
	s.clouds.SetSite(name, 0)
	s.sliderReads.forget(name, nil)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.sites[name]; ok {
		delete(s.sites, name)
		s.signalSite(name)
	}
}

// slot is the site name, made if new. Call with mu held.
func (s *Server) slot(name, path string) *siteSlot {
	sl, ok := s.sites[name]
	if !ok {
		sl = &siteSlot{name: name, ix: newIndex(emptySite), status: siteStatus{Name: name, Path: path}}
		sl.live.Store(sl.ix)
		s.sites[name] = sl
	}
	return sl
}

// siteIndex is the site name's current index.
func (s *Server) siteIndex(name string) (*index, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, ok := s.sites[name]
	if !ok {
		return nil, false
	}
	return sl.ix, true
}

// liveIndex is site name's index as it is served at each moment, read
// without a lock; nil if there is no such site.
func (s *Server) liveIndex(name string) *atomic.Pointer[index] {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sl, ok := s.sites[name]; ok {
		return &sl.live
	}
	return nil
}

// Sites are the names of the sites served, by name.
func (s *Server) Sites() []string {
	var out []string
	for _, st := range s.siteList() {
		out = append(out, st.Name)
	}
	return out
}

// siteList is every site's name and state, by name.
func (s *Server) siteList() []siteStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]siteStatus, 0, len(s.sites))
	for _, sl := range s.sites {
		out = append(out, sl.status)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// sitePages is every site with its index, by name.
func (s *Server) sitePages() []namedIndex {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]namedIndex, 0, len(s.sites))
	for name, sl := range s.sites {
		out = append(out, namedIndex{name, sl.ix})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name < out[j].name })
	return out
}

type namedIndex struct {
	name string
	ix   *index
}

// console is the paired console making a request, as the store has it now
// (an admin may have moved it since the request began).
func (s *Server) console(r *http.Request) (devices.Device, bool) {
	d, ok := pairedDevice(r)
	if !ok || s.devices == nil {
		return devices.Device{}, false
	}
	return s.devices.Lookup(d.Hash)
}

// requestSite is the site a request under /<site>/ is for, and its index:
// false, with the answer written, when there is no such site or a paired
// console asks for another site than its own.
func (s *Server) requestSite(w http.ResponseWriter, r *http.Request) (string, *index, bool) {
	name := r.PathValue("site")
	s.awaitStructure(name)
	ix, ok := s.siteIndex(name)
	if !ok {
		http.NotFound(w, r)
		return "", nil, false
	}
	if d, paired := s.console(r); paired && !isAdmin(r) {
		if d.Site == "" {
			d = s.adopt(d)
		}
		if d.Site != name {
			if r.Method == http.MethodGet && r.Header.Get("HX-Request") == "" {
				http.Redirect(w, r, BasePath(r)+"/", http.StatusSeeOther) // its own place
			} else {
				http.NotFound(w, r)
			}
			return "", nil, false
		}
	}
	return name, ix, true
}

// adopt gives a console that has no site the only one there is, if there is
// only one.
func (s *Server) adopt(d devices.Device) devices.Device {
	sites := s.siteList()
	if len(sites) != 1 {
		return d
	}
	if _, err := s.devices.Place(d.Hash, sites[0].Name, ""); err != nil {
		s.log.Error("place console", "name", d.Name, "err", err)
		return d
	}
	d.Site, d.Page = sites[0].Name, ""
	return d
}

// placeURL is the address of the page a console shows, under the request's
// ingress prefix: its page, or its site's first page if that is gone; ""
// when it has no site, or its site has no pages.
func (s *Server) placeURL(r *http.Request, d devices.Device) string {
	if d.Site == "" {
		d = s.adopt(d)
	}
	ix, ok := s.siteIndex(d.Site)
	if !ok || len(ix.site.Pages) == 0 {
		return ""
	}
	page := d.Page
	if _, ok := ix.pageBySlug[page]; !ok {
		page = ix.site.Pages[0].Slug
	}
	return BasePath(r) + "/" + d.Site + "/" + page
}

// handleRoot is /: for the admin the Core; for a paired console, the page
// it shows; for any other console, its status.
func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	if d, ok := s.console(r); ok && !isAdmin(r) {
		if u := s.placeURL(r, d); u != "" {
			http.Redirect(w, r, u, http.StatusSeeOther)
			return
		}
		s.handleStatus(w, r)
		return
	}
	s.handleCore(w, r)
}

// handleSiteRoot is /<site>/: the page a paired console of the site shows,
// or the site's first page.
func (s *Server) handleSiteRoot(w http.ResponseWriter, r *http.Request) {
	name, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	if d, paired := s.console(r); paired && !isAdmin(r) {
		if u := s.placeURL(r, d); u != "" {
			http.Redirect(w, r, u, http.StatusSeeOther)
			return
		}
	}
	if len(ix.site.Pages) == 0 {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, BasePath(r)+"/"+name+"/"+ix.site.Pages[0].Slug, http.StatusSeeOther)
}

// handleGoto answers a page's goto hook (fired by the SSE "goto" event when
// the admin moves its console) by sending it to the console's page.
func (s *Server) handleGoto(w http.ResponseWriter, r *http.Request) {
	u := BasePath(r) + "/"
	if d, ok := s.console(r); ok {
		if p := s.placeURL(r, d); p != "" {
			u = p
		}
	}
	w.Header().Set("HX-Redirect", u)
	w.WriteHeader(http.StatusOK)
}

// siteStatic serves the stylesheets, scripts and fonts under a site's
// addresses, which its pages ask for relative to their base (/<site>/).
func siteStatic(static http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = strings.TrimPrefix(r.URL.Path, "/"+r.PathValue("site"))
		r2.URL.RawPath = ""
		static.ServeHTTP(w, r2)
	}
}

// place moves a paired console to a page, and tells its open pages to go
// there.
func (s *Server) place(hash, siteName, page string) error {
	changed, err := s.devices.Place(hash, siteName, page)
	if err == nil && changed {
		s.mu.Lock()
		s.signalGoto(hash)
		s.mu.Unlock()
	}
	return err
}

// templateFailed shows, for each site that has it, that a template's
// error came, changed or went (the resolver's OnError), or that its result
// can't be used where it is written (fieldBad).
func (s *Server) templateFailed(id string) {
	var names []string
	s.mu.Lock()
	for name, sl := range s.sites {
		if sl.ix == nil {
			continue
		}
		if _, ok := sl.ix.fieldTpls[id]; ok {
			names = append(names, name)
		}
	}
	s.mu.Unlock()
	for _, name := range names {
		s.showTemplateProblems(name)
	}
}

// showTemplateProblems shows in the Core the site's templates that fail,
// as they are now; its themes show their own (showThemeProblems).
func (s *Server) showTemplateProblems(name string) {
	ix, ok := s.siteIndex(name)
	if !ok || ix == nil {
		return
	}
	var ps []site.Problem
	for id, t := range ix.fieldTpls {
		st, _ := s.src.State(id)
		switch {
		case t.Syntax == site.SyntaxEntity && tpl.Error(st) != "":
			ps = append(ps, site.Problem{Line: t.Line, Msg: fmt.Sprintf("entity: %s: it stays the entity it was, or shows unavailable until it names one", tpl.Error(st))})
		case t.Syntax == site.SyntaxJinja && st.State == "" && tpl.Error(st) != "":
			ps = append(ps, site.Problem{Line: t.Line, Msg: fmt.Sprintf("the template failed (%s): until it has a result, a text shows the template's own text, dimmed, and any other setting its default", tpl.Error(st))})
		case tpl.Error(st) != "":
			ps = append(ps, site.Problem{Line: t.Line, Msg: fmt.Sprintf("the template failed (%s): it shows its last value, or its default until it has one", tpl.Error(st))})
		case s.fieldWhy(id) != "":
			ps = append(ps, site.Problem{Line: t.Line, Msg: s.fieldWhy(id) + ": it shows its last good value, or its default until it has one"})
		}
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].Line < ps[j].Line })
	s.mu.Lock()
	defer s.mu.Unlock()
	sl, ok := s.sites[name]
	if !ok || sl.ix != ix {
		return // replaced: its own call shows the new one's
	}
	w := site.Format(sl.status.Path, "", ps)
	if slices.Equal(w, sl.tplWarnings) {
		return
	}
	sl.tplWarnings = w
	sl.joinWarnings()
	s.signalStatus()
}
