package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"sync"

	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// Layout templates (#85, decision 9a): a page's screen and its columns'
// widths, and a chart's, slider's or picture's size, written as
// templates. They lay the page out, so they can't be live slots: a page
// is drawn with their results, and a new result reloads the pages it lays
// out, at most once a themeGap per page, the gap a theme's reloads keep
// (nextPage). A page link's or a picture's navigation_path written as a
// template is read here too, but lays nothing out: its link is a live
// slot (slots.go).

// layoutRef is one layout template of a page: its owner, for its
// problems in the Core, its setting's key, and what its result must be.
type layoutRef struct {
	owner, key string
	t          site.Template
	kind       site.Kind
}

// layoutState is what a site's index keeps of its layout templates: each
// page link's last good page, by its owner|key, for when a result names a
// page the site doesn't have (the results checked by kind keep theirs in
// fieldState); and each page's last layout print, by its slug, with the
// state version it was worked out at, which the page's streams share.
type layoutState struct {
	mu     sync.Mutex
	links  map[string]string
	prints map[string]layoutPrinted
}

type layoutPrinted struct {
	version uint64
	print   string
}

// layoutValue is a layout template's result for page links (KindPath:
// the slug of one of the site's pages), or a size or a screen; ok false
// while it has none it can use: the setting takes its default.
func (s *Server) layoutValue(ix *index, r layoutRef) (string, bool) {
	d := s.drawing(r.owner)
	defer d.done()
	v, ok := d.value(r.key, r.t, r.kind)
	if !ok || r.kind != site.KindPath {
		return v, ok
	}
	slug, _ := site.ParsePath(v)
	key := r.owner + "|" + r.key
	g := ix.layout
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := ix.pageBySlug[slug]; !ok {
		d.note(tpl.ID(r.t), fmt.Sprintf("%s: the template gave %q, which is not one of the pages", r.key, v))
		last, had := g.links[key]
		return last, had
	}
	if g.links == nil {
		g.links = map[string]string{}
	}
	g.links[key] = slug
	return slug, true
}

// layoutField is a setting's layout template's result, from fs (key), as
// owner draws it; def while it has none, or the setting isn't one.
func (s *Server) layoutField(ix *index, owner string, fs site.Fields, key string, kind site.Kind, def string) string {
	t, ok := fs[key]
	if !ok {
		return def
	}
	v, ok := s.layoutValue(ix, layoutRef{owner, key, t, kind})
	if !ok {
		return def
	}
	if kind == site.KindLength {
		v, _ = site.ParseLength(v)
	}
	return v
}

// pageScreen is the screen page p is laid out for: its template's result,
// or its setting.
func (s *Server) pageScreen(ix *index, p site.Page) site.Screen {
	v := s.layoutField(ix, "page "+p.Slug, p.Layout, "screen", site.KindScreen, "")
	if sc, ok := site.ParseScreen(v); ok {
		return sc
	}
	return p.Screen
}

// colWidths are page p's columns' widths, one per column: their
// templates' results, or their settings.
func (s *Server) colWidths(ix *index, p site.Page) []string {
	out := make([]string, len(p.Cols))
	for i := range out {
		def := ""
		if i < len(p.ColWidths) {
			def = p.ColWidths[i]
		}
		out[i] = s.layoutField(ix, "page "+p.Slug, p.Layout, fmt.Sprintf("columns.%d.width", i), site.KindLength, def)
	}
	return out
}

// buttonPage is the page a sidebar's page link goes to: its template's
// result, or its setting; "" while a template has none (a label).
func (s *Server) buttonPage(ix *index, owner string, b site.Button) string {
	if !b.Nav {
		return b.Page
	}
	return s.layoutField(ix, owner, b.Fields, "navigation_path", site.KindPath, "")
}

// sectionLayout is section sec's picture or slider with its sizes and
// link written as templates worked out, and its chart's height ("" for
// the setting's); owner names it in the Core.
func (s *Server) sectionLayout(ix *index, owner string, sec site.Section) (pic *site.Picture, sl *site.Slider, chartHeight string) {
	f := func(key string, kind site.Kind, def string) string {
		return s.layoutField(ix, owner, sec.Layout, key, kind, def)
	}
	if p := sec.Picture; p != nil {
		cp := *p
		cp.Height, cp.Width = f("height", site.KindLength, p.Height), f("width", site.KindLength, p.Width)
		cp.Page = f("navigation_path", site.KindPath, p.Page)
		pic = &cp
	}
	if p := sec.Slider; p != nil {
		cp := *p
		cp.Height, cp.Width = f("height", site.KindLength, p.Height), f("width", site.KindLength, p.Width)
		sl = &cp
	}
	if sec.Chart != nil {
		chartHeight = f("height", site.KindLength, sec.Chart.Height)
	}
	return pic, sl, chartHeight
}

// layoutPrint is a print of page slug's layout templates' results, which
// its stream carries (layout=): a stream whose print is no longer the
// page's reloads it. It is worked out once a change of the states, for
// all of the page's streams.
func (s *Server) layoutPrint(ix *index, slug string) string {
	refs := ix.layoutRefs[slug]
	if len(refs) == 0 {
		return ""
	}
	version := s.src.Version()
	g := ix.layout
	g.mu.Lock()
	if p, ok := g.prints[slug]; ok && p.version == version {
		g.mu.Unlock()
		return p.print
	}
	g.mu.Unlock()
	h := sha256.New()
	for _, r := range refs {
		v, ok := s.layoutValue(ix, r)
		fmt.Fprintf(h, "%s|%s|%s|%s\n", r.owner, r.key, strconv.FormatBool(ok), v)
	}
	pr := hex.EncodeToString(h.Sum(nil))[:16]
	g.mu.Lock()
	if g.prints == nil {
		g.prints = map[string]layoutPrinted{}
	}
	g.prints[slug] = layoutPrinted{version, pr}
	g.mu.Unlock()
	return pr
}

// indexLayout maps the site's layout templates to the pages they lay out:
// a page's own and its sections' to it (a panel's to every page).
func (ix *index) indexLayout(st *site.Site) {
	ix.layout = &layoutState{}
	ix.layoutRefs = map[string][]layoutRef{}
	ix.layoutReads = map[string][]string{}
	add := func(slug, owner string, fs site.Fields, kinds map[string]site.Kind) {
		for key, t := range fs {
			k, ok := kinds[key]
			if !ok {
				continue
			}
			ix.layoutRefs[slug] = append(ix.layoutRefs[slug], layoutRef{owner, key, t, k})
			id := tpl.ID(t)
			if reads := ix.layoutReads[id]; len(reads) == 0 || reads[len(reads)-1] != slug {
				ix.layoutReads[id] = append(reads, slug)
			}
			ix.pageTpls[slug] = append(ix.pageTpls[slug], id)
		}
	}
	sizes := map[string]site.Kind{"height": site.KindLength, "width": site.KindLength}
	for _, p := range st.Pages {
		kinds := map[string]site.Kind{"screen": site.KindScreen}
		for i := range p.Cols {
			kinds[fmt.Sprintf("columns.%d.width", i)] = site.KindLength
		}
		add(p.Slug, "page "+p.Slug, p.Layout, kinds)
		n := 0
		for _, col := range p.Sections() {
			for _, sec := range col {
				add(p.Slug, "section "+sectionID(p.Slug, n), sec.Layout, sizes)
				n++
			}
		}
		slices.Sort(ix.pageTpls[p.Slug])
		ix.pageTpls[p.Slug] = slices.Compact(ix.pageTpls[p.Slug])
	}
}
