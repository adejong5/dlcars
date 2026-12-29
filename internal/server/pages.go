package server

import (
	"crypto/hmac"
	"fmt"
	"hash/fnv"
	"html/template"
	"maps"
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
	"github.com/adejong5/dlcars/internal/view"
)

// frameData is the common data every page needs (used by frame.html): titles,
// the sidebar blocks (primary navigation), and the page's functional
// controls (the button array top-right under the banner).
type frameData struct {
	// Layout is the print of the page's layout templates' results
	// (layout.go), which its stream carries.
	Layout string
	Title  string
	Banner string
	Site   string // installation name in the 01 panel (the site label)
	// SiteSlot and BannerSlot are the site's name's and the banner's live
	// slots, when templates write them (slots.go).
	SiteSlot, BannerSlot slotView
	Theme                string // color overlay stylesheet name ("" = the classic base)
	Base                 string // ingress path prefix ("" when standalone)
	Live                 bool   // open the SSE stream (dashboard pages)
	Page                 string // the dashboard page's path: its stream carries this page's elements only
	Watch                bool   // reload when the site or its problems change (the Core)
	Refresh              int    // load the page again every this many seconds (pairing); 0 = never
	Home                 bool   // the home block ("LCARS") links to HomeHref
	// HomeHref is the Core's LCARS tab for the admin, or a console's
	// status, relative to Base.
	HomeHref string
	AtHome   bool // and this is it
	// SiteHref is the site block's (01) link, relative to Base: the
	// site's first page; "" draws it as a block that isn't pressed.
	SiteHref string
	// ScreenW×ScreenH is the screen a dashboard is laid out for; 0 for the
	// Core's pages, which fit the window.
	ScreenW, ScreenH int
	Blocks           []blockLink
	// SideButtons are the frame's sidebar as the site file writes it, in
	// place of Blocks.
	SideButtons []buttonView
	// SideHeight is the sidebar's height as the server reckons it
	// (site.SidebarHeight), which tools/oldcheck compares with the
	// browser's; "" off a dashboard.
	SideHeight string
	Controls   []serverToggle
	// SitePanels are the site's panels (dashboards), drawn left of the
	// sidebar.
	SitePanels []panelView
	// Alert: the page follows LCARdS's alert mode, recolored by AlertCSS
	// (alert.go).
	Alert    bool
	AlertCSS template.CSS
	Overlay  overlayView
}

// CloseN is the closing block's number: 10, or the one after the last
// numbered block above it.
func (d frameData) CloseN() int {
	n := 9
	if d.SideButtons != nil {
		for _, b := range d.SideButtons {
			n = max(n, b.N)
		}
	} else {
		for _, b := range d.Blocks {
			n = max(n, b.N)
		}
	}
	return n + 1
}

// panelView is one of the site's panels: sections, or a sidebar of Buttons.
type panelView struct {
	Sections []sectionView
	Buttons  []buttonView
}

// buttonView is one sidebar button: a control (Toggle), an entity's state
// (State), a page link (Href; numbered N in the frame's sidebar, 0 in a
// panel), or a label. Color is the CSS color of a link or label.
type buttonView struct {
	// LinkSlot is the live slot of a link written as a template
	// (slots.go): the stream swaps the whole button.
	LinkSlot  string
	Label     string
	LabelSlot slotView // its name's live slot, or its page's title's
	// Short is a page link's or label's short form, drawn in place of
	// Label; "" none. With one, the button has no text slots: a name,
	// short name or title written as a template swaps it whole (LinkSlot).
	Short     string
	Color     string
	TextColor string
	Href      string
	N         int
	Here      bool
	Toggle    *serverToggle
	State     *serverToggle
}

// blockLink is one sidebar block. N is its number, from 3; Color picks its
// color: N's to 9, and then 4 to 8 in turn, as a sidebar's buttons take
// them. Filler blocks have no Href and render inert.
type blockLink struct {
	Slot  slotView // the title's live slot, if it has one
	N     int
	Color int
	Code  string // block text, e.g. "04-Thermal"
	Href  string
	Here  bool // this is the current page
}

// ── Site index ─────────────────────────────────────────────
//
// The dashboards come from the site file (package site). An index is the site
// plus the lookups the handlers need, built once per load and never mutated,
// so a reload swaps the whole index atomically under in-flight requests.

// liveElem is an element with its page-scoped identity: the HTML element id,
// SSE event name, and fallback-poll path segment are all ID.
type liveElem struct {
	ID   string
	Elem site.Elem
}

type index struct {
	site          *site.Site
	elemByID      map[string]liveElem       // poll target
	elemsByEntity map[string][]liveElem     // SSE fan-out
	cascadeByID   map[string][]site.Elem    // cascade sections
	cascadesByEnt map[string][]string       // entity → cascade ids
	chartByID     map[string]*chart.Spec    // chart sections
	chartsByEnt   map[string][]string       // entity → the charts redrawn when it changes: pies, donuts and gauges showing its state or its template's result, and charts whose source's entity its template names (chartFields)
	chartTpls     map[string]chartFields    // chart sections with templates
	sliderByID    map[string]*site.Slider   // slider sections
	timing        map[string]timing         // charts' and sliders' refresh, by id
	weatherByID   map[string]*site.Weather  // weather sections
	weathersByEnt map[string][]string       // entity → the weather sections showing it, its forecast or its alert
	slidersByEnt  map[string][]string       // entity → the sliders it is drawn on (its own, or named in their settings)
	controlsByEnt map[string][]site.Control // external control changes
	controlByID   map[string]site.Control   // actions
	// looks are the ways each control's buttons look on the pages, by
	// control id: the stream refreshes each look's slots with its own
	// button (ctl-<id>-<n>, pill-…, side-…, n its number here).
	looks      map[string][]site.ButtonLook
	pageBySlug map[string]site.Page
	// pageOf is the page of each element, cascade, chart and slider, by
	// id: a page's stream sends only its own.
	pageOf map[string]string
	// stateButtons are the entity buttons, by live slot (site.Button's
	// StateID), and stateSlots their slots by entity.
	stateButtons map[string]stateButton
	stateSlots   map[string][]string
	images       map[string]*site.Image // pictures' images from the images folder, by name (_/image/<name>)
	locals       map[string][]int       // pictures' images in Home Assistant's www folder: path → the sections' lines
	// picByID are the pictures of entities, by slot id (<page>-pic<n>),
	// and picsByEnt their slots by entity; cameras are the slots of
	// cameras', which show a new frame every cameraEvery.
	picByID   map[string]*site.Picture
	picsByEnt map[string][]string
	cameras   []string
	// themeReads are the states the pages' themes follow, with the pages
	// whose theme follows each: an entity, or a template's result
	// (themeFollows).
	themeReads map[string][]string
	// overlayTexts are the alert overlay's texts' templates, by their
	// results' ids: a change sends the overlay again.
	overlayTexts map[string]site.Template
	// fieldTpls are the templates of the site's settings but its themes',
	// by their results' ids, whose problems the Core shows; fieldIDs are
	// all of its templates' results, themes' included (fields.go).
	fieldTpls map[string]site.Template
	fieldIDs  []string
	// pageTpls are the results each page waits for as it loads: its
	// items' and cascades', and every control's and entity button's,
	// which may be in its sidebar or frame, and the alert overlay's texts.
	// Its theme waits for its own (pageTheme). slotTpls are the results each
	// live slot is drawn with, by slotKey.
	pageTpls map[string][]string
	slotTpls map[string][]string
	// pageSlots are the page-level texts written as templates, live slots
	// (slots.go), by id, and slotsByEnt their ids by the results they are
	// drawn with.
	pageSlots  map[string]pageSlot
	slotsByEnt map[string][]string
	// layoutRefs are each page's layout templates (layout.go), by slug,
	// and layoutReads the pages each one's result lays out, by its id.
	layoutRefs  map[string][]layoutRef
	layoutReads map[string][]string
	layout      *layoutState
}

// slotKey is a live slot's key in index.slotTpls and a stream's held
// slots: kind is "e" (an item), "c" (a cascade), "k" (a control, all of
// its looks), "s" (an entity button) or "t" (a page-level text, slots.go).
func slotKey(kind, id string) string { return kind + ":" + id }

// stateButton is an entity button with its color while not lit: the
// sidebar blocks' colors in turn.
type stateButton struct {
	site.Button
	Off string
}

// emptySite has no pages: the Core says how to start one.
var emptySite = &site.Site{Label: "LCARS"}

// cascadeRows is how many cells stack in one data-cascade column.
const cascadeRows = 3

func newIndex(st *site.Site) *index {
	ix := &index{
		site:          st,
		elemByID:      map[string]liveElem{},
		elemsByEntity: map[string][]liveElem{},
		cascadeByID:   map[string][]site.Elem{},
		cascadesByEnt: map[string][]string{},
		chartByID:     map[string]*chart.Spec{},
		chartTpls:     map[string]chartFields{},
		chartsByEnt:   map[string][]string{},
		sliderByID:    map[string]*site.Slider{},
		timing:        map[string]timing{},
		weatherByID:   map[string]*site.Weather{},
		weathersByEnt: map[string][]string{},
		slidersByEnt:  map[string][]string{},
		controlsByEnt: map[string][]site.Control{},
		controlByID:   map[string]site.Control{},
		looks:         map[string][]site.ButtonLook{},
		pageBySlug:    map[string]site.Page{},
		pageOf:        map[string]string{},
		stateButtons:  map[string]stateButton{},
		stateSlots:    map[string][]string{},
		picByID:       map[string]*site.Picture{},
		picsByEnt:     map[string][]string{},
		themeReads:    map[string][]string{},
		overlayTexts:  map[string]site.Template{},
		images:        st.Images,
		locals:        st.LocalImages(),
	}
	addLook := func(id string, l site.ButtonLook) {
		if !slices.ContainsFunc(ix.looks[id], func(x site.ButtonLook) bool { return sameLook(x, l) }) {
			ix.looks[id] = append(ix.looks[id], l)
		}
	}
	for _, t := range overlayTemplates(st) {
		ix.overlayTexts[tpl.ID(t)] = t
	}
	for _, p := range st.Pages {
		ix.pageBySlug[p.Slug] = p
		for _, id := range themeFollows(p.Theme) {
			ix.themeReads[id] = append(ix.themeReads[id], p.Slug)
		}
		for _, pl := range p.Controls {
			addLook(pl.ID, pl.Look)
		}
		for _, pn := range p.Panels {
			for _, b := range pn.Buttons {
				if b.Control != "" {
					addLook(b.Control, b.Look)
				}
			}
		}
		n, nc, nch, ns, npic, nw := 0, 0, 0, 0, 0, 0
		for _, col := range p.Sections() {
			for _, sec := range col {
				if w := sec.Weather; w != nil {
					id := fmt.Sprintf("%s-wx%d", p.Slug, nw)
					nw++
					ix.weatherByID[id] = w
					ix.pageOf[id] = p.Slug
					for _, ent := range weatherReads(w) {
						ix.weathersByEnt[ent] = append(ix.weathersByEnt[ent], id)
					}
					continue
				}
				for _, g := range sec.Groups {
					for _, pl := range g {
						addLook(pl.ID, pl.Look)
					}
				}
				if pc := sec.Picture; pc != nil && pc.Entity != "" {
					id := fmt.Sprintf("%s-pic%d", p.Slug, npic)
					npic++
					ix.picByID[id] = pc
					ix.pageOf[id] = p.Slug
					ix.picsByEnt[pc.Entity] = append(ix.picsByEnt[pc.Entity], id)
					if entityDomain(pc.Entity) == "camera" {
						ix.cameras = append(ix.cameras, id)
					}
					continue
				}
				if sec.Slider != nil {
					id := fmt.Sprintf("%s-slider%d", p.Slug, ns)
					ns++
					ix.sliderByID[id] = sec.Slider
					ix.timing[id] = timingOf(sec)
					ix.pageOf[id] = p.Slug
					for _, ent := range slices.Concat([]string{sec.Slider.Entity}, sec.Slider.States, sliderTpls(sec.Slider)) {
						ix.slidersByEnt[ent] = append(ix.slidersByEnt[ent], id)
					}
					continue
				}
				if sec.Kind == site.KindChart {
					id := fmt.Sprintf("%s-chart%d", p.Slug, nch)
					ix.chartByID[id] = sec.Chart
					ix.timing[id] = timingOf(sec)
					ix.pageOf[id] = p.Slug
					nch++
					if chart.IsValue(sec.Chart.Type) {
						for _, se := range sec.Chart.Series {
							if se.Stats == nil && se.Group == nil && !slices.Contains(ix.chartsByEnt[se.Entity], id) {
								ix.chartsByEnt[se.Entity] = append(ix.chartsByEnt[se.Entity], id)
							}
						}
					}
					if cf := newChartFields(sec); len(cf.IDs) > 0 {
						ix.chartTpls[id] = cf
						for _, tid := range cf.Redraw {
							if !slices.Contains(ix.chartsByEnt[tid], id) {
								ix.chartsByEnt[tid] = append(ix.chartsByEnt[tid], id)
							}
						}
					}
					continue
				}
				if sec.Kind == site.KindCascade {
					id := fmt.Sprintf("%s-casc%d", p.Slug, nc)
					nc++
					ix.cascadeByID[id] = sec.Elems
					ix.pageOf[id] = p.Slug
					for _, e := range sec.Elems {
						ix.cascadesByEnt[e.Entity] = append(ix.cascadesByEnt[e.Entity], id)
					}
					continue
				}
				for _, e := range sec.Elems {
					le := liveElem{ID: fmt.Sprintf("%s-%d", p.Slug, n), Elem: e}
					ix.elemByID[le.ID] = le
					ix.pageOf[le.ID] = p.Slug
					ix.elemsByEntity[e.Entity] = append(ix.elemsByEntity[e.Entity], le)
					n++
				}
			}
		}
	}
	for _, b := range st.Sidebar {
		if b.Control != "" {
			addLook(b.Control, b.Look)
		}
	}
	for _, bs := range st.Buttons() {
		for i, b := range bs {
			if b.StateID != "" {
				ix.stateButtons[b.StateID] = stateButton{Button: b, Off: blockFill(i)}
				ix.stateSlots[b.Entity] = append(ix.stateSlots[b.Entity], b.StateID)
			}
		}
	}
	for _, c := range st.Controls {
		ix.controlsByEnt[c.Entity] = append(ix.controlsByEnt[c.Entity], c)
		ix.controlByID[c.ID] = c
	}
	ix.indexSlots(st)
	ix.indexFields(st)
	ix.indexLayout(st)
	return ix
}

// shows reports whether the site shows an entity anywhere a change of it
// is streamed: an element, a cascade, a pie, donut or gauge, a slider, an
// entity button or a control.
func (ix *index) shows(id string) bool {
	return len(ix.elemsByEntity[id]) > 0 || len(ix.cascadesByEnt[id]) > 0 || len(ix.chartsByEnt[id]) > 0 ||
		len(ix.slidersByEnt[id]) > 0 || len(ix.stateSlots[id]) > 0 || len(ix.controlsByEnt[id]) > 0 ||
		len(ix.picsByEnt[id]) > 0 || len(ix.weathersByEnt[id]) > 0 || len(ix.themeReads[id]) > 0 || len(ix.slotsByEnt[id]) > 0 ||
		len(ix.layoutReads[id]) > 0 || ix.hasOverlayText(id)
}

// sameLook reports whether two buttons look the same: what they show and
// their colors.
func sameLook(a, b site.ButtonLook) bool {
	return a.ShowName == b.ShowName && a.ShowState == b.ShowState && slices.Equal(a.StateContent, b.StateContent) &&
		a.Color == b.Color && a.Text == b.Text && maps.EqualFunc(a.Fields, b.Fields, func(x, y site.Template) bool { return x.Key() == y.Key() })
}

// look is the number of a control's look among its looks (ix.looks); 0
// for one the pages don't use.
func (ix *index) look(id string, l site.ButtonLook) int {
	return max(0, slices.IndexFunc(ix.looks[id], func(x site.ButtonLook) bool { return sameLook(x, l) }))
}

// sidebarBlocks builds the sidebar: one block per dashboard page (from
// 03) plus inert fillers up to 09, marking the current page. A title
// written as a template is its live slot.
func (s *Server) sidebarBlocks(ix *index, current string) []blockLink {
	var ps []blockLink
	n := 3
	for _, p := range ix.site.Pages {
		ps = append(ps, blockLink{
			Slot:  s.liveSlot(ix, titleSlot(p.Slug)),
			N:     n,
			Color: blockColor(n),
			Code:  fmt.Sprintf("%02d-%s", n, s.pageTitle(p).Text),
			Href:  p.Slug,
			Here:  p.Slug == current,
		})
		n++
	}
	for ; n <= 9; n++ {
		ps = append(ps, blockLink{N: n, Color: n, Code: fmt.Sprintf("%02d", n)})
	}
	return ps
}

// blockColor is the color of the page block numbered n: its own to 9,
// then 4 to 8 in turn (3 and 9 are both the elbow's).
func blockColor(n int) int {
	if n <= 9 {
		return n
	}
	return 4 + (n-10)%5
}

// blockFill is the color of a sidebar's i-th button, a link's or a label's
// or an entity button's while not lit: the sidebar blocks' colors in turn.
func blockFill(i int) string { return fmt.Sprintf("var(--block-%d-fill)", 4+i%5) }

// fillText is the text color for a button whose fill is css, a resolved
// color, and whose text the site file leaves out: on one of
// render.TextFills, the text that reads on that fill in the theme or the
// alert shown (render.ThemeText, alertCSS), falling back to def; "" for
// other fills, which no alert changes, or the theme's.
func fillText(css, def string) string {
	name, ok := strings.CutPrefix(css, "var(")
	if !ok {
		return ""
	}
	name, ok = strings.CutSuffix(name, ")")
	if !ok || !slices.Contains(render.TextFills, name) {
		return ""
	}
	return "var(" + render.TextVar(name) + ", " + def + ")"
}

// elemView carries one rendered element to the dash template; Kind picks the
// block, and the matching field is populated.
type elemView struct {
	ID      string
	Kind    site.ElemKind
	Corners string // cells: the class names that round the pill's ends (pillCorners)
	Tile    view.Tile
	Bar     view.Bar
	Meter   view.MeterBlock
	Readout view.Readout
}

func (s *Server) renderElem(le liveElem) elemView {
	var waiting bool
	le.Elem, waiting = s.resolveElem(le.ID, le.Elem)
	st, ok := s.src.State(le.Elem.Entity)
	ev := elemView{ID: le.ID, Kind: le.Elem.Kind}
	switch le.Elem.Kind {
	case site.ElemBar:
		ev.Bar = view.RenderBar(le.Elem.Bar, st.State, ok)
		ev.Bar.Waiting = waiting
	case site.ElemMeter:
		ev.Meter = view.RenderMeterBlock(le.Elem.Meter, st.State, ok)
		ev.Meter.Waiting = waiting
	case site.ElemReadout:
		ev.Readout = view.RenderReadout(le.Elem.Readout, st.State, ok)
		ev.Readout.Waiting = waiting
	default:
		ev.Tile = view.RenderTile(le.Elem.Tile, st.State, ok)
		ev.Tile.Waiting = waiting
	}
	// A short name stands in for no name: screen readers get the entity's.
	for _, l := range []struct{ label, short *string }{{&ev.Bar.Label, &ev.Bar.Short}, {&ev.Meter.Label, &ev.Meter.Short},
		{&ev.Readout.Label, &ev.Readout.Short}, {&ev.Tile.Label, &ev.Tile.Short}} {
		if *l.short != "" && *l.label == "" {
			*l.label = friendlyName(le.Elem.Entity, st)
		}
	}
	return ev
}

// friendlyName is an entity's name: its friendly name, or its id.
func friendlyName(entity string, st ha.State) string {
	if fn, ok := st.Attributes["friendly_name"].(string); ok && fn != "" {
		return fn
	}
	return entity
}

// fragData returns the template data matching an elemView's fragment kind.
func (ev elemView) fragData() any {
	switch ev.Kind {
	case site.ElemBar:
		return ev.Bar
	case site.ElemMeter:
		return ev.Meter
	case site.ElemReadout:
		return ev.Readout
	default:
		return ev.Tile
	}
}

// renderCascade formats a cascade section's entities into data-cascade columns
// (cascadeRows cells per column, color row classes cycled diagonally).
func (s *Server) renderCascade(id string, elems []site.Elem) [][]cascadeCell {
	phase := cascadePhase(time.Now())
	var cols [][]cascadeCell
	for i := 0; i < len(elems); i += cascadeRows {
		var col []cascadeCell
		for j := i; j < i+cascadeRows && j < len(elems); j++ {
			e, waiting := s.resolveElem(fmt.Sprintf("%s.%d", id, j), elems[j])
			st, ok := s.src.State(e.Entity)
			t := view.RenderTile(e.Tile, st.State, ok)
			c := cascadeCell{Row: (i/cascadeRows+j-i)%7 + 1, Text: t.Value, Unit: t.Unit, Anim: t.Anim, AnimStyle: t.AnimStyle, Delay: phase}
			var cls []string
			if t.Word {
				cls = append(cls, "val-word")
			}
			if waiting {
				cls = append(cls, "tpl-waiting")
			}
			c.Cls = strings.Join(cls, " ")
			col = append(col, c)
		}
		cols = append(cols, col)
	}
	return cols
}

// The theme's data cascade color cycle: 6000ms, starting 200ms after a cell
// appears, and dark at its start.
const cascadeCycleMs, cascadeStartMs = 6000, 200

// cascadePhase is the animation-delay that joins a newly rendered cascade cell
// to the color cycle where the clock has it. A live cascade re-renders whole
// whenever one of its entities changes; without this every re-render would
// restart the cycle from its dark start, and a busy cascade would stay mostly
// dark.
func cascadePhase(now time.Time) string {
	return strconv.FormatInt(cascadeStartMs-now.UnixMilli()%cascadeCycleMs, 10) + "ms"
}

// pillCorners is the class names that round the ends of the i-th of n pills
// in a grid cols across (0 is the default, 2): round-l for its left end and
// round-r for its right. rounded is the pill's own setting (site.PillRounded),
// which wins. Without it, an end beside another pill in its row is square;
// other ends are rounded or square by a hash of seed and the side, so a pill
// keeps its shape across reloads and on every page that shows it; a pill
// alone in its grid is rounded at both ends.
func pillCorners(seed string, i, n, cols int, rounded string) string {
	switch rounded {
	case "both":
		return " round-l round-r"
	case "none":
		return ""
	case "left":
		return " round-l"
	case "right":
		return " round-r"
	}
	if n == 1 {
		return " round-l round-r"
	}
	if cols == 0 {
		cols = 2
	}
	col := i % cols
	round := func(side string) bool {
		h := fnv.New32a()
		h.Write([]byte(seed + "|" + side))
		return h.Sum32()>>31 == 1 // FNV's low bits barely mix; its top bit does
	}
	var out string
	if col == 0 && round("l") {
		out += " round-l"
	}
	if (col == cols-1 || i == n-1) && round("r") {
		out += " round-r"
	}
	return out
}

type sectionView struct {
	Heading  string
	Kind     string
	PillCols int
	Color    string
	// HeadSlot and ColorSlot are its heading's and color's live slots,
	// when templates write them (slots.go); SecID is its element id, which
	// its color's rule names.
	HeadSlot, ColorSlot slotView
	SecID               string
	ID                  string // cascade and weather sections: the swap target id
	Elems               []elemView
	ValueW              string // readouts: the value slot's width, for the widest value (readoutValueW)
	Chart               chartView
	Slider              sliderView
	Picture             pictureView
	Cascade             [][]cascadeCell
	Weather             weatherView
	// Control bezel: each group of toggles renders in one bezel piece. BotGroup
	// is the last group (bottom/base piece); MidGroups are the earlier ones
	// (middle pieces). A non-empty BotGroup marks the section as a bezel.
	MidGroups [][]serverToggle
	BotGroup  []serverToggle
}

type dashData struct {
	frameData
	Cols      [][]sectionView
	ColWidths []string // each column's CSS width; "" the stylesheet's
	RowWidth  string   // the row's width as site.ColumnsWidth reckons it, for tools/oldcheck
}

// homeHref is where a page's home block goes, from a page whose base is
// root ("" for the server's own pages, "../" under /<site>/).
func homeHref(r *http.Request, root string) string {
	if isAdmin(r) {
		if root == "" {
			return tabLCARS
		}
		return root
	}
	return root + "_/status"
}

// handleDash renders a page of a site, /<site>/<slug>, with the site's
// addresses as its base. A paired console's page is remembered, so it comes
// back to it.
func (s *Server) handleDash(w http.ResponseWriter, r *http.Request) {
	name, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	p, ok := ix.pageBySlug[r.PathValue("slug")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	if d, paired := s.console(r); paired {
		if _, err := s.devices.Place(d.Hash, name, p.Slug); err != nil {
			s.log.Error("place console", "name", d.Name, "err", err)
		}
	}
	s.awaitTemplates(r.Context(), ix.pageTpls[p.Slug])
	screen := s.pageScreen(ix, p)
	data := dashData{frameData: frameData{
		Title: s.pageTitle(p).Text, Banner: s.pageBanner(ix.site, p).Text, Site: s.siteName(ix.site).Text,
		SiteSlot: s.liveSlot(ix, siteNameSlot()), BannerSlot: s.liveSlot(ix, bannerSlot(p.Slug)),
		Theme: s.pageTheme(r.Context(), name, p.Slug), Base: BasePath(r) + "/" + name, Live: true, Page: p.Slug,
		Home: true, HomeHref: homeHref(r, "../"), SiteHref: ix.site.Pages[0].Slug, Blocks: s.sidebarBlocks(ix, p.Slug), Controls: s.pageControls(ix, p),
		ScreenW: screen.W, ScreenH: screen.H, SideHeight: strconv.FormatFloat(site.SidebarHeight(screen), 'f', 2, 64),
		Layout: s.layoutPrint(ix, p.Slug),
	}, ColWidths: s.colWidths(ix, p), RowWidth: strconv.FormatFloat(site.ColumnsWidth(screen, p.Panels), 'f', 2, 64)}
	if ix.site.Sidebar != nil {
		data.SideButtons = s.sidebarButtons(ix, p, ix.site.Sidebar, -1)
	}
	if ix.site.Follows() {
		mode := s.openAlert(w, r, name)
		data.Alert, data.AlertCSS, data.Overlay = true, s.alertCSS(data.Theme, mode), s.overlayFor(r, ix, mode)
	}
	// Element ids number the page's sections in Sections order, as the
	// index does: the panels', then the columns'.
	n, nc, nch, ns, npic, nw, nsec := 0, 0, 0, 0, 0, 0, 0
	for ci, col := range p.Sections() {
		var cv []sectionView
		for _, sec := range col {
			secID := sectionID(p.Slug, nsec)
			nsec++
			sv := sectionView{Heading: s.sectionHeading(secID, sec).Text, Kind: sec.Kind, PillCols: sec.PillCols, Color: sec.Color,
				HeadSlot: s.liveSlot(ix, headSlot(secID)), ColorSlot: s.liveSlot(ix, colorSlot(secID))}
			if sv.ColorSlot.ID != "" {
				sv.SecID = secID
			}
			// Its sizes and link written as templates: their results.
			pic, slider, chartHeight := s.sectionLayout(ix, "section "+secID, sec)
			for gi, group := range sec.Groups {
				var ts []serverToggle
				var rounded []string
				for _, pl := range group {
					if c, ok := ix.controlByID[pl.ID]; ok {
						ts = append(ts, s.toggleView(c, pl.Look, ix.look(pl.ID, pl.Look)))
						rounded = append(rounded, pl.Rounded)
					}
				}
				for i := range ts {
					ts[i].Corners = pillCorners(fmt.Sprintf("%s-%d", ts[i].ID, ts[i].Look), i, len(ts), sec.PillCols, rounded[i])
				}
				if gi == len(sec.Groups)-1 {
					sv.BotGroup = ts // last group → bottom (base) piece
				} else {
					sv.MidGroups = append(sv.MidGroups, ts)
				}
			}
			if w := sec.Weather; w != nil {
				sv.ID = fmt.Sprintf("%s-wx%d", p.Slug, nw)
				nw++
				sv.Weather = s.renderWeather(sv.ID, w)
			} else if pic != nil {
				sv.Picture = s.pictureFor(ix, pic, sv.Heading, fmt.Sprintf("%s-pic%d", p.Slug, npic))
				if pic.Entity != "" {
					npic++
				}
				sv.Picture.LinkSlot = s.liveSlot(ix, linkSlot(secID)).ID
			} else if sec.Slider != nil {
				sv.ID = fmt.Sprintf("%s-slider%d", p.Slug, ns)
				ns++
				sv.Slider = sliderView{ID: sv.ID, Height: slider.Height, Width: slider.Width}
			} else if sec.Kind == site.KindChart {
				sv.ID = fmt.Sprintf("%s-chart%d", p.Slug, nch)
				nch++
				sv.Chart = s.chartSlot(sv.ID, sec.Chart)
				sv.Chart.Height = chartHeight
				if cf, ok := ix.chartTpls[sv.ID]; ok && len(cf.Redraw) > 0 {
					sv.Chart.Live = true // redrawn with its templates' results
				}
			} else if sec.Kind == site.KindCascade {
				sv.ID = fmt.Sprintf("%s-casc%d", p.Slug, nc)
				nc++
				sv.Cascade = s.renderCascade(sv.ID, ix.cascadeByID[sv.ID])
			} else {
				widest := 0.0
				for i, e := range sec.Elems {
					ev := s.renderElem(ix.elemByID[fmt.Sprintf("%s-%d", p.Slug, n)])
					if sec.Kind == site.KindCells {
						ev.Corners = pillCorners(e.Entity+"|"+e.Tile.Label, i, len(sec.Elems), sec.PillCols, e.Rounded)
					}
					sv.Elems = append(sv.Elems, ev)
					n++
					if e.Kind == site.ElemReadout {
						widest = max(widest, e.Readout.Widest())
					}
				}
				if sec.Kind == site.KindReadouts {
					sv.ValueW = readoutValueW(widest)
				}
			}
			cv = append(cv, sv)
		}
		if ci < len(p.Panels) {
			data.SitePanels = append(data.SitePanels, panelView{Sections: cv, Buttons: s.sidebarButtons(ix, p, p.Panels[ci].Buttons, ci)})
		} else {
			data.Cols = append(data.Cols, cv)
		}
	}
	if err := s.render.Page(w, "dash", data); err != nil {
		s.log.Error("render page", "slug", p.Slug, "err", err)
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}

// pictureFor is picture pc's view, under heading; id is its slot when it
// shows an entity's picture.
func (s *Server) pictureFor(ix *index, pc *site.Picture, heading, id string) pictureView {
	img := pc.Image
	if pc.Local != "" {
		img = s.localImage(pc.Local)
	}
	v := newPictureView(heading, pc, img)
	if pc.Entity != "" {
		v.ID = id
		v.Src = s.pictureSrc(pc.Entity, time.Now())
		v.Sized = entityDomain(pc.Entity) == "camera"
	}
	if pc.Page != "" {
		v.Href = pc.Page
		if tp, ok := ix.pageBySlug[pc.Page]; ok {
			v.Link = s.pageTitle(tp).Text
		}
	}
	return v
}

// sidebarButtons builds a sidebar of buttons for page p: panel's (its
// number), or the frame's (-1; numbered: its page links are numbered from
// 03, as the page blocks are). A link or label without a color takes the
// sidebar blocks' colors in turn. A name written as a template, or the
// title of a page link without one, is a live slot.
func (s *Server) sidebarButtons(ix *index, p site.Page, buttons []site.Button, panel int) []buttonView {
	var bs []buttonView
	n := 3
	numbered := panel < 0
	for i, b := range buttons {
		bv := buttonView{Label: b.Label, Color: b.Color, TextColor: b.TextColor}
		id := fmt.Sprintf("%s-%d", buttonsSlot(panel), i)
		b.Page = s.buttonPage(ix, id, b) // a link written as a template: its result
		if b.Nav {
			bv.LinkSlot = s.liveSlot(ix, linkSlot(p.Slug+"-"+id)).ID
		}
		switch {
		case b.Entity != "" || b.Control != "": // drawn as their own toggles, below
		case hasShort(b):
			if ps, ok := ix.pageSlots[linkSlot(p.Slug+"-"+id)]; ok && ps.frag != nil {
				bv.LinkSlot = ps.ID
			}
			bv.Label = s.buttonName(ix, id, b).Text
			if _, ok := b.Fields["name"]; !ok && b.Label != "" {
				bv.Label = b.Label
			}
			bv.Short = s.slotText(id, "short_name", b.Fields, b.Short).Text
		default:
			if _, ok := b.Fields["name"]; ok {
				bv.LabelSlot = s.liveSlot(ix, id)
				bv.Label = bv.LabelSlot.Text
			} else if bv.Label == "" && b.Page != "" {
				bv.LabelSlot = s.liveSlot(ix, titleSlot(b.Page))
			}
		}
		if bv.Color == "" {
			bv.Color = blockFill(i)
		}
		switch {
		case b.Control != "":
			if c, ok := ix.controlByID[b.Control]; ok {
				tv := s.toggleView(c, b.Look, ix.look(b.Control, b.Look))
				bv.Toggle = &tv
			}
		case b.Entity != "":
			sv := s.stateView(ix.stateButtons[b.StateID])
			bv.State = &sv
		case b.Page != "":
			bv.Href, bv.Here = b.Page, b.Page == p.Slug
			if bv.Label == "" {
				bv.Label = s.pageTitle(ix.pageBySlug[b.Page]).Text
			}
			if numbered {
				bv.N = n
				n++
			}
		case b.Nav && numbered:
			n++ // a link with no page yet keeps its number
		}
		if bv.TextColor == "" && !bv.Here {
			bv.TextColor = fillText(bv.Color, "black") // the current page's is --here-text
		}
		bs = append(bs, bv)
	}
	return bs
}

// pageControls resolves a page's control IDs to live toggle views.
func (s *Server) pageControls(ix *index, p site.Page) []serverToggle {
	var ts []serverToggle
	for _, pl := range p.Controls {
		if c, ok := ix.controlByID[pl.ID]; ok {
			ts = append(ts, s.toggleView(c, pl.Look, ix.look(pl.ID, pl.Look)))
		}
	}
	return ts
}

// handleCell returns one live element's fragment (the fallback-poll target).
// Cascade section ids resolve to the whole cascade body.
func (s *Server) handleCell(w http.ResponseWriter, r *http.Request) {
	name, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	if sp, ok := ix.chartByID[id]; ok {
		var results string
		if cf, ok := ix.chartTpls[id]; ok {
			sp, results = s.resolveChart(r.Context(), id, sp, cf)
		}
		s.serveChart(w, r, name, id, sp, results)
		return
	}
	if sl, ok := ix.sliderByID[id]; ok {
		s.serveSlider(w, r, name, id, sl)
		return
	}
	if wx, ok := ix.weatherByID[id]; ok {
		if err := s.render.Fragment(w, "weather-body", s.renderWeather(id, wx)); err != nil {
			s.log.Error("render weather", "err", err)
			http.Error(w, "render error", http.StatusInternalServerError)
		}
		return
	}
	if elems, ok := ix.cascadeByID[id]; ok {
		if err := s.render.Fragment(w, "cascade-cols", s.renderCascade(id, elems)); err != nil {
			s.log.Error("render cascade", "err", err)
			http.Error(w, "render error", http.StatusInternalServerError)
		}
		return
	}
	le, ok := ix.elemByID[id]
	if !ok {
		http.NotFound(w, r)
		return
	}
	ev := s.renderElem(le)
	if err := s.render.Fragment(w, string(ev.Kind), ev.fragData()); err != nil {
		s.log.Error("render cell", "err", err)
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}

// ── Controls (hx-post actions) ─────────────────────────────────

// serverToggle is a control's button in one of its looks (Look, its
// number among the control's looks): Label is always its name, for
// screen readers and a tooltip when ShowName hides it.
type serverToggle struct {
	ID                  string
	Look                int
	Label               string
	Short               string // its short form, drawn in place of Label; "" none
	State               string
	ShowName, ShowState bool
	On                  bool
	Unavailable         bool   // its entity is unavailable, unknown or missing
	Waiting             bool   // a text shows a Jinja2 template's own text, for want of a result: dimmed
	Colors              string // the look's colors, as the theme's variables: an inline style
	Corners             string // in a controls section: the class names that round its slot's pill (pillCorners)
	// Entity is a templated entity's: the one it was drawn with, which a
	// press acts on; "" for a control whose entity is written.
	Entity string
}

// Shown is the name a toggle draws: its short form, or its name.
func (t serverToggle) Shown() string {
	if t.Short != "" {
		return t.Short
	}
	return t.Label
}

// lit is a toggle's state as its class names it: on, off or unavailable.
func (t serverToggle) Lit() string {
	switch {
	case t.On:
		return "on"
	case t.Unavailable:
		return "unavailable"
	}
	return "off"
}

func (s *Server) toggleView(c site.Control, l site.ButtonLook, n int) serverToggle {
	c, l, waiting := s.resolveControl(c, l, n)
	st, ok := s.src.State(c.Entity)
	if !ok {
		st.State = "unavailable"
	}
	t := newToggle(c, l, n, st, c.Active(st.State))
	t.Entity = s.drew(c.Entity, st)
	t.Waiting = waiting
	return t
}

// newToggle is c's button in look l (number n), its entity in st, lit or
// not (on: the state the press is about to make, after an action).
func newToggle(c site.Control, l site.ButtonLook, n int, st ha.State, on bool) serverToggle {
	gone := !on && unavailable(st.State)
	state := stateContent(l.StateContent, st, onoff(on))
	if gone {
		state = "Unavailable"
	}
	return serverToggle{ID: c.ID, Look: n, Label: c.Label, Short: c.Short, State: state,
		ShowName: l.ShowName, ShowState: l.ShowState, On: on, Unavailable: gone, Colors: lookColors(l)}
}

// stateView is an entity button as it is now: lit while on, unavailable
// while unavailable, unknown or missing, and otherwise off, in the sidebar
// blocks' color unless its look gives one. Its state shows as its states'
// word, or as the state with spaces for its underscores. ID is its live
// slot.
func (s *Server) stateView(b stateButton) serverToggle {
	b, waiting := s.resolveButton(b)
	st, ok := s.src.State(b.Entity)
	if !ok {
		st.State = "unavailable"
	}
	on, gone := st.State == "on", unavailable(st.State)
	word, ok := b.States[st.State]
	switch {
	case ok:
	case gone:
		word = "Unavailable"
	default:
		word = view.StateText(st.State)
	}
	label := b.Label
	if label == "" {
		label = friendlyName(b.Entity, st)
	}
	l := b.Look
	if l.Color.Inactive == "" {
		l.Color.Inactive = b.Off
	}
	return serverToggle{ID: b.StateID, Label: label, Short: b.Short, State: stateContent(l.StateContent, st, word),
		ShowName: l.ShowName, ShowState: l.ShowState, On: on, Unavailable: gone, Waiting: waiting, Colors: lookColors(l)}
}

// unavailable reports whether a state is Home Assistant's unavailable or
// unknown, which LCARdS colors as unavailable.
func unavailable(state string) bool { return state == "unavailable" || state == "unknown" }

// lookColors sets a look's colors as the theme's variables, which every
// kind of button reads: a quick control, a controls section's, a panel's.
// A fill given without its text takes the text that reads on it
// (fillText), else the theme's.
func lookColors(l site.ButtonLook) string {
	activeText, inactiveText := l.Text.Active, l.Text.Inactive
	if activeText == "" && l.Color.Active != "" {
		activeText = fillText(l.Color.Active, "var(--theme-active-text)")
	}
	if inactiveText == "" && l.Color.Inactive != "" {
		inactiveText = fillText(l.Color.Inactive, "var(--theme-inactive-text)")
	}
	var vs []string
	for _, v := range [][2]string{
		{"--active-color", l.Color.Active}, {"--active-text", activeText},
		{"--inactive-color", l.Color.Inactive}, {"--inactive-text", inactiveText},
		{"--unavailable-color", l.Color.Unavailable}, {"--unavailable-text", l.Text.Unavailable},
	} {
		if v[1] != "" {
			vs = append(vs, v[0]+":"+v[1])
		}
	}
	return strings.Join(vs, ";")
}

// stateContent is what a button's state shows, as Home Assistant's tile
// card's state_content: "state" is the state's word (a control's ON or
// OFF, as the button is lit), and an attribute its value (a brightness in
// percent), joined with " · ". Attributes the entity doesn't have are left
// out; with none, the word.
func stateContent(content []string, st ha.State, word string) string {
	var parts []string
	for _, c := range content {
		if c == "state" {
			parts = append(parts, word)
		} else if v, ok := attrText(c, st.Attributes[c]); ok {
			parts = append(parts, v)
		}
	}
	if len(parts) == 0 {
		return word
	}
	return strings.Join(parts, " · ")
}

// attrText is an attribute's value as a button shows it: numbers rounded
// to one decimal, a brightness (0 to 255) in percent, lists joined.
func attrText(name string, v any) (string, bool) {
	switch v := v.(type) {
	case nil:
		return "", false
	case float64:
		if name == "brightness" {
			return strconv.Itoa(int(math.Round(v/255*100))) + "%", true
		}
		return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64), true
	case bool:
		return onoff(v), true
	case string:
		return v, v != ""
	case []any:
		var ps []string
		for _, x := range v {
			if t, ok := attrText(name, x); ok {
				ps = append(ps, t)
			}
		}
		return strings.Join(ps, ", "), len(ps) > 0
	}
	return fmt.Sprint(v), true
}

// handleAction presses a control (its tap_action) and returns the updated button
// (?s=pill returns the pill-toggle variant, ?s=side the side-toggle one). The
// service set is reflected
// optimistically; SSE/poll reconcile the real state. A control whose
// action has a confirmation is pressed only with ?confirm= the key of the
// call the press makes (callKey): otherwise the answer is the button as it
// was and the question, naming that call (confirm.go).
//
// Only htmx requests are accepted (HX-Request: true). A cross-site form cannot
// set that header and a cross-site script that tries triggers a CORS preflight
// the server never grants, so this blocks CSRF even on old browsers that send
// no Sec-Fetch-Site/Origin for http.CrossOriginProtection to check.
func (s *Server) handleAction(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	_, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	c, ok := ix.controlByID[r.PathValue("id")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	// The look the pressed button has (?look=n), for the button sent back.
	look, n := c.Look, 0
	if v, err := strconv.Atoi(r.URL.Query().Get("look")); err == nil && v >= 0 && v < len(ix.looks[c.ID]) {
		look, n = ix.looks[c.ID][v], v
	}
	c, look, waiting := s.resolveControl(c, look, n)
	st, _ := s.src.State(c.Entity)
	mirror := c.Entity
	pressed, err := s.pressed(r.Context(), c, st, r.URL.Query().Get("e"))
	if err != nil {
		s.log.Warn("control not pressed", "control", c.ID, "line", c.Line, "err", err)
		http.Error(w, "this control can't act now", http.StatusConflict)
		return
	}
	pst := st // the state of the entity it acts on
	if c.EntityTpl != nil && pressed.Entity != tpl.Mirrored(st) {
		pst, _ = s.src.State(pressed.Entity)
	}
	call, ok := pressed.Pressed(pst.State)
	var ask *confirmView
	if ok && c.Confirm != nil && !c.Confirm.Exempts(s.consoleUser(r)) {
		if key := r.URL.Query().Get("confirm"); key == "" || !hmac.Equal([]byte(key), []byte(callKey(call))) {
			// not asked yet, or asked about another call than this press
			// would make now: ask (again), naming this one
			ask = newConfirm(r, c, call, n)
			ok = false
		}
	}
	if ok {
		if err := s.src.CallService(call.Domain, call.Service, call.Data, call.Target); err != nil {
			s.log.Error("call service", "entity", pressed.Entity, "err", err)
			http.Error(w, "service call failed", http.StatusBadGateway)
			return
		}
		if len(c.Call) > 0 || c.EntityTpl != nil {
			// data's values only at debug: a lock's code, a message's text
			s.log.Info("control pressed", "control", c.ID, "action", call.Domain+"."+call.Service, "target", call.Target, "data", slices.Sorted(maps.Keys(call.Data)))
			s.log.Debug("control pressed: data", "control", c.ID, "data", call.Data)
		}
	} else {
		call.On = c.Active(st.State)
	}
	on := call.On
	frag := "toggle"
	switch r.URL.Query().Get("s") {
	case "pill":
		frag = "pill-toggle"
	case "side":
		frag = "side-toggle"
	}
	tv := newToggle(c, look, n, st, on)
	tv.Entity = s.drew(mirror, st)
	tv.Waiting = waiting
	if err := s.render.Fragment(w, frag, tv); err != nil {
		s.log.Error("render toggle", "err", err)
		http.Error(w, "render error", http.StatusInternalServerError)
		return
	}
	if ask != nil {
		if err := s.render.Fragment(w, "confirm", ask); err != nil {
			s.log.Error("render confirmation", "err", err)
		}
	}
}

// demoToggleID is the component demo's toggle, which presses nothing.
const demoToggleID = "demo"

// handleDemoCell draws the component demo's chart.
func (s *Server) handleDemoCell(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("id") != demoChartID {
		http.NotFound(w, r)
		return
	}
	s.serveChart(w, r, "", demoChartID, demoChart(), "")
}

// handleDemoAction presses the component demo's toggle: it changes only
// itself.
func (s *Server) handleDemoAction(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if r.PathValue("id") != demoToggleID {
		http.NotFound(w, r)
		return
	}
	on := !s.demoOn.Load()
	s.demoOn.Store(on)
	if err := s.render.Fragment(w, "toggle", demoToggle(on)); err != nil {
		s.log.Error("render toggle", "err", err)
	}
}

func demoToggle(on bool) serverToggle {
	return serverToggle{ID: demoToggleID, Label: "Demo", State: onoff(on), ShowName: true, ShowState: true, On: on}
}

// onoff is a two-state word as the server writes it, in its own case; the
// stylesheet draws it in capitals.
func onoff(on bool) string {
	if on {
		return "On"
	}
	return "Off"
}

// ── Component demo (/components) ───────────────────────────────────

type cascadeCell struct {
	Row       int
	Text      string
	Unit      string // a state word's unit (view.Tile.Unit), in its own case
	Cls       string // extra classes for the cell
	Anim      string // the value's animation classes (view.Tile.Anim)
	AnimStyle string // and its timing
	Delay     string // animation-delay for live cells (cascadePhase); "" = the theme's
}

type navItem struct {
	Label string
	Href  string
}

type galleryImage struct {
	Src, Alt, Caption string
}

type galleryData struct {
	Thumbs bool
	Images []galleryImage
}

type accordionData struct {
	Title, Body string
}

type indexData struct {
	frameData
	Palette   []string // theme color names (--<name> vars + utility classes)
	Gauges    []view.Gauge
	Bars      []view.Bar
	Readouts  []view.Readout
	Toggle    serverToggle
	Meters    []view.Meter
	Chart     chartView
	Cascade   [][]cascadeCell
	NavItems  []navItem
	Image     pictureView
	Bracket   pictureView
	Gallery   galleryData
	Accordion accordionData
	Weather   []weatherView // each layout's
}

func (s *Server) handleComponents(w http.ResponseWriter, r *http.Request) {
	data := indexData{
		frameData: s.coreFrame(r, tabComponents, "Components"),
		Palette:   site.Palette,
		Gauges: []view.Gauge{
			{Label: "Cold", Display: "58.0°F", Frac: 0.10, OK: true},
			{Label: "Comfort", Display: "71.0°F", Frac: 0.53, OK: true},
			{Label: "Hot", Display: "84.0°F", Frac: 0.97, OK: true},
		},
		Bars: []view.Bar{
			{Label: "Download", Display: "842 Mb/s", Frac: 0.84, Color: "var(--ice)"},
			{Label: "Upload", Display: "31 Mb/s", Frac: 0.31, Color: "var(--african-violet)"},
			{Label: "Ping", Display: "12 ms", Frac: 0.12, Color: "var(--gold)"},
		},
		Readouts: []view.Readout{
			view.RenderReadout(view.ReadoutSpec{Label: "Deck 2", Min: 50, Max: 90, Unit: "°F", Decimals: 0, Colors: view.EvenColors(site.LevelStops, 50, 90)}, "63", true),
			view.RenderReadout(view.ReadoutSpec{Label: "Core", Min: 0, Max: 100, Unit: "%", Decimals: 0, Colors: view.EvenColors(site.LevelStops, 0, 100)}, "88", true),
			view.RenderReadout(view.ReadoutSpec{Label: "Aux", Min: 0, Max: 100, Unit: "%", Decimals: 0, Colors: view.EvenColors(site.LevelStops, 0, 100)}, "unknown", true),
		},
		Meters: []view.Meter{
			view.RenderMeter(25, 0, 100, 16, 2, view.EvenColors(site.LevelStops, 0, 100)),
			view.RenderMeter(60, 0, 100, 16, 2, view.EvenColors(site.LevelStops, 0, 100)),
			view.RenderMeter(90, 0, 100, 12, 3, view.EvenColors(site.LevelStops, 0, 100)),
		},
		Chart:    chartView{ID: demoChartID},
		Cascade:  demoCascade(),
		NavItems: s.demoNav(r),
		Image:    pictureView{Title: "Forward Sensor", Src: "_/static/placeholder.svg", Alt: "placeholder", Frame: "picture"},
		Bracket:  pictureView{Src: "_/static/placeholder.svg", Alt: "placeholder", Frame: "bracket", Height: "10rem", Fit: "contain"},
		Gallery: galleryData{Thumbs: true, Images: []galleryImage{
			{Src: "_/static/placeholder.svg", Alt: "one", Caption: "Deck 1"},
			{Src: "_/static/placeholder.svg", Alt: "two", Caption: "Deck 2"},
		}},
		Accordion: accordionData{Title: "Diagnostics", Body: "Collapsible detail — secondary readouts tucked away until needed."},
	}
	data.Toggle = demoToggle(s.demoOn.Load())
	for _, d := range demoWeathers {
		data.Weather = append(data.Weather, s.renderWeather(d.ID, d.Weather))
	}
	if err := s.render.Page(w, "demo", data); err != nil {
		s.log.Error("render components", "err", err)
		http.Error(w, "render error", http.StatusInternalServerError)
	}
}

// demoNav links the demo's nav-button row to the pages of the first site
// the request may open (empty when it has none).
func (s *Server) demoNav(r *http.Request) []navItem {
	sites := s.visibleSites(r)
	if len(sites) == 0 {
		return nil
	}
	var items []navItem
	for _, p := range sites[0].ix.site.Pages {
		items = append(items, navItem{Label: s.pageTitle(p).Text, Href: sites[0].name + "/" + p.Slug})
	}
	return items
}

// visibleSites are the sites a request may open: a paired console's own,
// or every site.
func (s *Server) visibleSites(r *http.Request) []namedIndex {
	all := s.sitePages()
	d, paired := s.console(r)
	if !paired || isAdmin(r) {
		return all
	}
	for _, si := range all {
		if si.name == d.Site {
			return []namedIndex{si}
		}
	}
	return nil
}

// demoChartID is the component demo's chart.
const demoChartID = "components-chart"

// demoChart is twelve hours of the mock's fabricated history (whatever the
// source: serveChart reads the mock for it), with a threshold.
func demoChart() *chart.Spec {
	return &chart.Spec{Type: chart.Area, Span: 12 * time.Hour, Axes: []chart.Axis{{}},
		Thresholds: []chart.Threshold{{Value: 78, Label: "Warm"}},
		Series:     []chart.Series{{Entity: demoEntity, Label: "Deck 1", Unit: "°F"}}}
}

// demoCascade builds a sample number grid for the component demo, the same
// on every page load.
func demoCascade() [][]cascadeCell {
	rnd := rand.New(rand.NewPCG(1, 2))
	pattern := []int{1, 1, 2, 3, 3, 4, 5, 6, 7}
	cols := make([][]cascadeCell, 12)
	for c := range cols {
		col := make([]cascadeCell, len(pattern))
		for i, p := range pattern {
			col[i] = cascadeCell{Row: p, Text: digits(rnd, 1+rnd.IntN(6))}
		}
		cols[c] = col
	}
	return cols
}

func digits(rnd *rand.Rand, n int) string {
	s := make([]byte, n)
	for i := range s {
		s[i] = byte('0' + rnd.IntN(10))
	}
	return string(s)
}

// readoutValueW is the width of a readout stack's value slot for its
// widest value, n ch of the value's font (view.ReadoutSpec.Widest), with
// its padding.
func readoutValueW(n float64) string {
	return fmt.Sprintf("calc(%.2fch + 0.7rem)", n)
}

// hasOverlayText reports whether id is the result of a template of the
// alert overlay's texts.
func (ix *index) hasOverlayText(id string) bool {
	_, ok := ix.overlayTexts[id]
	return ok
}
