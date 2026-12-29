package server

import (
	"fmt"
	"html/template"
	"strings"

	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// Page-level texts written as templates (#85 step 7) are live slots: the
// site's name, each page's title and banner, a sidebar's page links' and
// labels' names, and each section's heading and color. A new result is
// sent on the stream and swaps only its slot, as an item's does; no page
// reloads.

// pageSlot is one live slot: ID is its event and the sse-swap name of the
// elements showing it, Page the page it is on ("" every page), Tids the
// results it is drawn with. value works its text out, or for a color its
// style rule.
type pageSlot struct {
	ID    string
	Page  string
	Tids  []string
	Color bool
	value func(s *Server) slotView
	// frag, for a link written as a template, draws the whole button or
	// picture it is, in place of value.
	frag func(s *Server) (string, error)
}

// slotView is a slot as it is drawn: its text, dimmed while it shows a
// Jinja2 template's own text (Waiting), or a section's color rule.
type slotView struct {
	ID      string
	Text    string
	Waiting bool
	Rule    template.CSS
}

// slotValue is a slot's template's result for a setting of kind k, for
// owner, or ok false while it has none it can use (fieldDraw.value).
func (s *Server) slotValue(owner, key string, t site.Template, k site.Kind) (v string, ok, waiting bool) {
	d := s.drawing(owner)
	defer d.done()
	v, ok = d.value(key, t, k)
	return v, ok, d.waiting
}

// slotText is a text setting's slot: its template's result, or def while
// it has none; a setting written out is def.
func (s *Server) slotText(owner, key string, fs site.Fields, def string) slotView {
	t, ok := fs[key]
	if !ok {
		return slotView{Text: def}
	}
	v, ok, waiting := s.slotValue(owner, key, t, site.KindText)
	if !ok {
		return slotView{Text: def}
	}
	return slotView{Text: v, Waiting: waiting}
}

// siteName is the site's name as its slot shows it.
func (s *Server) siteName(st *site.Site) slotView {
	return s.slotText("site name", "site", st.Fields, st.Label)
}

// pageTitle is a page's title as its slots show it: its template's result,
// or until it has one, its slug.
func (s *Server) pageTitle(p site.Page) slotView {
	return s.slotText("page "+p.Slug, "title", p.Fields, p.Title)
}

// pageBanner is a page's banner: its template's result, or the default
// banner of the site's name and the title, following theirs.
func (s *Server) pageBanner(st *site.Site, p site.Page) slotView {
	if _, ok := p.Fields["banner"]; ok {
		return s.slotText("page "+p.Slug, "banner", p.Fields, site.DefaultBanner("", p.Slug))
	}
	if !p.AutoBanner {
		return slotView{Text: p.Banner}
	}
	title := s.pageTitle(p)
	name := slotView{}
	if st.Named {
		name = s.siteName(st)
	}
	return slotView{Text: site.DefaultBanner(name.Text, title.Text), Waiting: name.Waiting || title.Waiting}
}

// sectionHeading is a section's heading: its template's result, or none.
func (s *Server) sectionHeading(id string, sec site.Section) slotView {
	return s.slotText("section "+id, "heading", sec.Head, sec.Heading)
}

// sectionColor is a section's color rule: its bezel's and its readouts'
// color, as its template's result gives it; none while it has no color
// result, for the theme's.
func (s *Server) sectionColor(id string, sec site.Section) slotView {
	t, ok := sec.Head["color"]
	if !ok {
		return slotView{}
	}
	v, ok, _ := s.slotValue("section "+id, "color", t, site.KindColor)
	if !ok {
		return slotView{}
	}
	css, err := site.ResolveColor(strings.TrimSpace(v))
	if err != nil {
		return slotView{}
	}
	return slotView{Rule: template.CSS(fmt.Sprintf("#%s{--bezel-color:%s;--ro-color:%s;--ro-text:black}", id, css, css))}
}

// buttonName is a sidebar's page link's or label's name: its template's
// result, or until it has one, the linked page's title.
func (s *Server) buttonName(ix *index, owner string, b site.Button) slotView {
	def := slotView{}
	if p, ok := ix.pageBySlug[s.buttonPage(ix, owner, b)]; ok {
		def = s.pageTitle(p)
	}
	if _, ok := b.Fields["name"]; !ok {
		return def
	}
	return s.slotText(owner, "name", b.Fields, def.Text)
}

// hasShort reports whether a page link or label has a short name, written
// out or as a template.
func hasShort(b site.Button) bool {
	_, ok := b.Fields["short_name"]
	return ok || b.Short != ""
}

// liveSlot is the live slot id as a page draws it, or none (zero) when the
// site has no such slot: the page draws the setting as written.
func (s *Server) liveSlot(ix *index, id string) slotView {
	ps, ok := ix.pageSlots[id]
	if !ok {
		return slotView{}
	}
	if ps.frag != nil {
		return slotView{ID: id}
	}
	return s.slotDraw(ps)
}

// slotDraw is a slot as it is drawn, with its id.
func (s *Server) slotDraw(ps pageSlot) slotView {
	v := ps.value(s)
	v.ID = ps.ID
	return v
}

// slotFrag is a slot's fragment on the stream: its text, or its rule.
func (s *Server) slotFrag(ps pageSlot) (string, error) {
	if ps.frag != nil {
		return ps.frag(s)
	}
	if ps.Color {
		return s.render.FragmentHTML("slot-color", s.slotDraw(ps))
	}
	return s.render.FragmentHTML("slot-text", s.slotDraw(ps))
}

// Slot ids.
func siteNameSlot() string                { return "slot-site" }
func titleSlot(slug string) string        { return "slot-title-" + slug }
func bannerSlot(slug string) string       { return "slot-banner-" + slug }
func sectionID(slug string, n int) string { return fmt.Sprintf("%s-sec%d", slug, n) }
func headSlot(sec string) string          { return sec + "-head" }
func colorSlot(sec string) string         { return sec + "-color" }

// linkSlot is the slot of a link written as a template: a picture's, for
// its section (sectionID), or a sidebar button's, for its page and its
// buttons' slot (one per page, as a link is lit on its own page).
func linkSlot(of string) string { return of + "-link" }

// buttonsSlot is the prefix of a sidebar's buttons' slots: the frame's
// (panel -1) or a panel's.
func buttonsSlot(panel int) string {
	if panel < 0 {
		return "slot-side"
	}
	return fmt.Sprintf("slot-panel%d", panel)
}

// indexSlots adds the site's live slots to the index, each by the
// results it is drawn with.
func (ix *index) indexSlots(st *site.Site) {
	ix.pageSlots = map[string]pageSlot{}
	ix.slotsByEnt = map[string][]string{}
	ids := func(fs site.Fields, keys ...string) []string {
		var out []string
		for _, k := range keys {
			if t, ok := fs[k]; ok {
				out = append(out, tpl.ID(t))
			}
		}
		return out
	}
	add := func(ps pageSlot) {
		if len(ps.Tids) == 0 {
			return
		}
		ix.pageSlots[ps.ID] = ps
		for _, id := range ps.Tids {
			ix.slotsByEnt[id] = append(ix.slotsByEnt[id], ps.ID)
		}
		if ps.Page != "" {
			ix.pageOf[ps.ID] = ps.Page
		}
	}
	siteIDs := ids(st.Fields, "site")
	add(pageSlot{ID: siteNameSlot(), Tids: siteIDs, value: func(s *Server) slotView { return s.siteName(st) }})
	for _, p := range st.Pages {
		titleIDs := ids(p.Fields, "title")
		add(pageSlot{ID: titleSlot(p.Slug), Tids: titleIDs, value: func(s *Server) slotView { return s.pageTitle(p) }})
		banner := ids(p.Fields, "banner")
		if p.AutoBanner {
			banner = titleIDs
			if st.Named {
				banner = append(append([]string(nil), siteIDs...), titleIDs...)
			}
		}
		add(pageSlot{ID: bannerSlot(p.Slug), Page: p.Slug, Tids: banner, value: func(s *Server) slotView { return s.pageBanner(st, p) }})
		n, npic := 0, 0
		for _, col := range p.Sections() {
			for _, sec := range col {
				id := sectionID(p.Slug, n)
				n++
				add(pageSlot{ID: headSlot(id), Page: p.Slug, Tids: ids(sec.Head, "heading"), value: func(s *Server) slotView { return s.sectionHeading(id, sec) }})
				add(pageSlot{ID: colorSlot(id), Page: p.Slug, Tids: ids(sec.Head, "color"), Color: true, value: func(s *Server) slotView { return s.sectionColor(id, sec) }})
				if sec.Picture != nil {
					camID := fmt.Sprintf("%s-pic%d", p.Slug, npic)
					if sec.Picture.Entity != "" {
						npic++
					}
					add(pageSlot{ID: linkSlot(id), Page: p.Slug, Tids: ids(sec.Layout, "navigation_path"), frag: func(s *Server) (string, error) {
						pic, _, _ := s.sectionLayout(ix, "section "+id, sec)
						return s.render.FragmentHTML("picture-over", s.pictureFor(ix, pic, s.sectionHeading(id, sec).Text, camID))
					}})
				}
			}
		}
	}
	buttons := func(panel int, bs []site.Button) {
		for i, b := range bs {
			if b.Entity != "" || b.Control != "" {
				continue
			}
			id := fmt.Sprintf("%s-%d", buttonsSlot(panel), i)
			// A link written as a template, or a button with a short name
			// whose names are: the whole button, on each page, so its
			// screen readers' name follows them.
			whole := ids(b.Fields, "navigation_path")
			if hasShort(b) {
				whole = append(whole, ids(b.Fields, "name", "short_name")...)
				if tp, ok := ix.pageBySlug[b.Page]; ok && b.Label == "" {
					whole = append(whole, ids(tp.Fields, "title")...)
				}
			} else {
				add(pageSlot{ID: id, Tids: ids(b.Fields, "name"), value: func(s *Server) slotView { return s.buttonName(ix, id, b) }})
			}
			for _, p := range st.Pages {
				add(pageSlot{ID: linkSlot(p.Slug + "-" + id), Page: p.Slug, Tids: whole, frag: func(s *Server) (string, error) {
					bs := st.Sidebar
					if panel >= 0 {
						bs = p.Panels[panel].Buttons
					}
					return s.render.FragmentHTML("side-link", s.sidebarButtons(ix, p, bs, panel)[i])
				}})
			}
		}
	}
	if len(st.Pages) > 0 {
		for ci, pn := range st.Pages[0].Panels {
			if pn.Buttons != nil {
				buttons(ci, pn.Buttons)
			}
		}
	}
	buttons(-1, st.Sidebar)
}
