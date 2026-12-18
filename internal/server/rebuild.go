package server

import (
	"strings"

	"github.com/adejong5/dlcars/internal/site"
)

// rebuild is what a new build of a site changed from the build it
// replaces (site.ChangedPages): every page, or the pages it names. The
// pages it changed reload and forget what was kept of them (drawings,
// learned reads, problems); the others carry on as they are, their element
// ids and templates the same.
type rebuild struct {
	all   bool
	old   *site.Site
	pages map[string]bool // by slug
}

// rebuilt compares st with the build site name serves now.
func (s *Server) rebuilt(name string, st *site.Site) rebuild {
	ix, ok := s.siteIndex(name)
	if !ok || ix.site == emptySite {
		return rebuild{all: true}
	}
	all, changed := site.ChangedPages(ix.site, st)
	re := rebuild{all: all, old: ix.site, pages: map[string]bool{}}
	for _, slug := range changed {
		re.pages[slug] = true
	}
	return re
}

// changed reports whether the page slug changed.
func (re rebuild) changed(slug string) bool { return re.all || re.pages[slug] }

// gone reports whether an id drawn on a page (an element's, a chart's, a
// slider's: the page's slug, a dash, and the rest) is on a page that
// changed. An id on no page (the site's own) is the same.
func (re rebuild) gone(id string) bool {
	if re.all {
		return true
	}
	slug := ""
	for _, p := range re.old.Pages {
		if (id == p.Slug || strings.HasPrefix(id, p.Slug+"-")) && len(p.Slug) > len(slug) {
			slug = p.Slug
		}
	}
	return slug != "" && re.pages[slug]
}

// ownerID is the id of a template result's owner (fieldDraw.owner): an
// element's or a chart's id, "section <id>", "page <slug>".
func ownerID(owner string) string {
	for _, p := range []string{"section ", "page "} {
		if id, ok := strings.CutPrefix(owner, p); ok {
			return id
		}
	}
	return owner
}
