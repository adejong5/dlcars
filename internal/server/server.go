// Package server wires the HTTP routes and middleware for Duotronic LCARS: the
// rendered pages, the SSE stream and fallback poll, control actions, /healthz,
// and the optional JSON debug API.
package server

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"html/template"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/clouds"
	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/echarts"
	"github.com/adejong5/dlcars/internal/forecast"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/slider"
	"github.com/adejong5/dlcars/internal/tpl"
)

// chartEngines is how many charts are drawn at once, each on its own
// JavaScript engine (internal/echarts).
const chartEngines = 2

// Server holds shared dependencies for the HTTP handlers.
type Server struct {
	fullWarned onceAMinute // when the pairing list was last logged as full
	signIns    signInLimit // wrong admin keys of the last minute
	copyWarned onceAMinute // when a swapped-out console token was last logged

	// OnBuild, when set, is told of each site built from its structural
	// templates' results (structure.go), to check it as a loaded site
	// file is; without it the server shows the site's own warnings.
	OnBuild func(name, path string, st *site.Site)
	structs structures // the sites built from structural templates

	cfg config.Config
	log *slog.Logger
	// src is Home Assistant's states with the templates' results and the
	// weather entities' forecasts among them (tpl.<hash>,
	// forecast.<object_id>), which the pages follow as they follow
	// entities;
	// ha is Home Assistant's alone, for what else the source does
	// (history, files, LCARdS's events).
	src     ha.Source
	ha      ha.Source
	tpl     *tpl.Resolver
	fc      *forecast.Follower // the weather sections' entities' forecasts
	clouds  *clouds.Follower   // the Earth's clouds for their planets
	hist    *historyCache      // nil when the source keeps no history
	render  *render.Renderer
	charts  *echarts.Engine
	sliders *slider.Engine
	globes  globeCache // weather sections' planets (weather.go)

	themes themeEngine // pages' themes from entities and templates (theme.go)
	fields fieldState  // templated settings' results (fields.go)
	drawn  drawnState  // templated entities drawn on buttons (fields.go)
	// sliderReads are the entities sliders' drawings asked for that their
	// settings don't name (sliderreads.go).
	sliderReads sliderReads
	alert       alertColors   // each theme's colors in each alert mode
	targets     consoleAlerts // alerts aimed at single consoles (targets.go)
	sound       alertSounds   // LCARdS's alert sounds (sound.go)
	// charts' drawings by site|id|width|height|alert|theme, for their
	// entities' states, and sliders' by their whole request (drawings.go)
	chartDrawings  drawings[string, template.HTML]
	sliderDrawings drawings[[32]byte, *slider.Result]
	frags          sharedFrags    // the streams' fragments, rendered once (sse.go)
	devices        *devices.Store // nil: pairing off
	demoOnce       sync.Once
	demo           chartSource // the component demo chart's own mock
	mux            *http.ServeMux

	demoOn atomic.Bool // the component demo's toggle

	local localImages // pictures' images fetched from Home Assistant's www folder
	pics  entityPics  // entity pictures fetched from Home Assistant

	mu      sync.Mutex
	sites   map[string]*siteSlot   // by name
	streams map[chan string]stream // open SSE streams → what they are told of

	addonInfo func(context.Context) (ha.AddonInfo, error) // nil outside the app
	cert      func() *x509.Certificate                    // the consoles' certificate; nil without HTTPS
}

// New builds a Server with its routes registered, serving no site (only the
// Core and component demo) until SetSite is called.
func New(cfg config.Config, log *slog.Logger, src ha.Source, rnd *render.Renderer) *Server {
	resolver := tpl.New(src, log)
	fc := forecast.New(resolver.Source(), src, log)
	s := &Server{cfg: cfg, log: log, src: fc.Source(), ha: src, tpl: resolver, fc: fc, render: rnd, mux: http.NewServeMux(),
		sites: map[string]*siteSlot{}, streams: map[chan string]stream{},
		charts: echarts.New(chartEngines), sliders: slider.New(sliderEngines)}
	s.chartDrawings.max, s.sliderDrawings.max = chartsKept, slidersKept
	s.themes.gap = themeGap
	if cfg.CloudsBase != "" {
		s.clouds = clouds.New(cfg.CloudsBase, log)
	}
	resolver.OnError = s.templateFailed
	if h, ok := src.(ha.Historian); ok {
		s.hist = newHistoryCache(h)
	}
	s.routes()
	return s
}

// Close stops what the server runs besides its handlers: the templates'
// resolver, and the engines charts and sliders are drawn in that are idle.
// Call it once the handlers have stopped.
func (s *Server) Close() {
	s.tpl.Close()
	s.fc.Close()
	s.clouds.Close()
	s.charts.Close()
	s.sliders.Close()
}

// stream is what an open SSE stream is told of: its site's reloads (a page
// of the site), or every site's and their problems (the Core and a
// console's status), and its console's moves.
type stream struct {
	site    string // "": watches every site's status
	page    string // the site's page it is open on; "": every page
	console string // the paired console's hash; "": none
}

// The events a stream's channel carries.
const (
	evReload = "reload"
	evGoto   = "goto"
)

// signalSite tells the site's pages to reload, and the status watchers.
// Call with mu held.
func (s *Server) signalSite(name string) {
	for ch, st := range s.streams {
		if st.site == name || st.site == "" {
			send(ch, evReload)
		}
	}
}

// signalPages tells the pages of a site that a new build of it changed
// (rebuild) to reload, and the status watchers. Call with mu held.
func (s *Server) signalPages(name string, re rebuild) {
	for ch, st := range s.streams {
		if st.site == "" || st.site == name && (st.page == "" || re.changed(st.page)) {
			send(ch, evReload)
		}
	}
}

// signalStatus tells the status watchers (the Core, a console's status) to
// reload. Call with mu held.
func (s *Server) signalStatus() {
	for ch, st := range s.streams {
		if st.site == "" {
			send(ch, evReload)
		}
	}
}

// signalGoto tells a console's open pages to go to its page. Call with mu
// held.
func (s *Server) signalGoto(console string) {
	for ch, st := range s.streams {
		if st.console == console {
			send(ch, evGoto)
		}
	}
}

func send(ch chan string, ev string) {
	select {
	case ch <- ev:
	default: // full: the page is reloading already
	}
}

// SetAddonInfo gives the Core a way to ask the Supervisor about the app
// (its config folder and console port).
func (s *Server) SetAddonInfo(f func(context.Context) (ha.AddonInfo, error)) {
	s.addonInfo = f
}

// hintRanges tells a fabricating source the range each bar, meter and readout
// shows its entity on, and a slider the entities its settings name (a
// marker's, a band's), so mock values fall inside it.
func hintRanges(h ha.RangeHinter, st *site.Site) {
	for _, p := range st.Pages {
		for _, col := range p.Sections() {
			for _, sec := range col {
				if sec.Chart != nil && (sec.Chart.Type == chart.Gauge || sec.Chart.Type == chart.RadialBar) {
					lo, hi := chart.GaugeRange(*sec.Chart)
					for _, e := range sec.Elems {
						h.HintRange(e.Entity, lo, hi)
					}
				} else if sec.Chart != nil {
					for _, e := range sec.Elems {
						if a := sec.Chart.Axes[e.Series.Axis]; a.Min != nil && a.Max != nil {
							h.HintRange(e.Entity, *a.Min, *a.Max)
						}
					}
				}
				if sl := sec.Slider; sl != nil {
					if lo, hi, ok := sliderRange(sl); ok {
						for _, id := range sl.States {
							h.HintRange(id, lo, hi)
						}
					}
				}
				for _, e := range sec.Elems {
					switch e.Kind {
					case site.ElemBar:
						h.HintRange(e.Entity, 0, e.Bar.Max)
					case site.ElemMeter:
						h.HintRange(e.Entity, e.Meter.Min, e.Meter.Max)
					case site.ElemReadout:
						if e.Readout.Max > e.Readout.Min { // a readout without max shows any state
							h.HintRange(e.Entity, e.Readout.Min, e.Readout.Max)
						}
					}
				}
			}
		}
	}
}

// sliderRange is the range a slider's control gives, when it gives both
// ends.
func sliderRange(sl *site.Slider) (lo, hi float64, ok bool) {
	c, _ := sl.Config["control"].(map[string]any)
	lp, okl := c["min"].(*float64)
	hp, okh := c["max"].(*float64)
	if !okl || !okh || lp == nil || hp == nil {
		return 0, 0, false
	}
	return min(*lp, *hp), max(*lp, *hp), true
}

// subscribe returns a channel of the events st is told of.
func (s *Server) subscribe(st stream) (<-chan string, func()) {
	ch := make(chan string, 2)
	s.mu.Lock()
	s.streams[ch] = st
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.streams, ch)
		s.mu.Unlock()
	}
}

// Handler returns the root handler with middleware applied: everything,
// with the cross-origin check inside the logger so rejected requests are
// logged. It reads no X-Ingress-Path: only the sidebar's port does
// (IngressHandler).
func (s *Server) Handler() http.Handler {
	return s.logRequests(http.NewCrossOriginProtection().Handler(securityHeaders(compress(s.mux))))
}

// sidebarHandler is Handler with the ingress proxy's path prefix applied.
func (s *Server) sidebarHandler() http.Handler {
	return s.ingress(s.Handler())
}

func (s *Server) routes() {
	// A site's pages are /<site>/<page>, and what its pages ask for is under
	// /<site>/_/. The server's own pages are under /_/, which no site can
	// name, except the Core's LCARS tab at / and the health check.
	static := render.Static()
	s.mux.HandleFunc("GET /{$}", s.handleRoot) // the Core's LCARS tab, or a console's page
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.Handle("GET /_/static/", static)
	s.mux.HandleFunc("GET /_/status", s.handleStatus)          // a console's status
	s.mux.HandleFunc("GET /_/pages", s.handlePages)            // the sites' pages and their addresses
	s.mux.HandleFunc("GET /_/components", s.handleComponents)  // component demo
	s.mux.HandleFunc("GET /_/globe/{file}", s.handleDemoGlobe) // its weather sections' planets
	s.mux.HandleFunc("GET /_/sse", s.handleSSE)
	s.mux.HandleFunc("GET /_/reload", s.handleReload)
	s.mux.HandleFunc("GET /_/goto", s.handleGoto)
	s.mux.HandleFunc("GET /_/cells/{id}", s.handleDemoCell)
	s.mux.HandleFunc("POST /_/action/{id}", s.handleDemoAction)
	s.mux.HandleFunc("GET /_/consoles", s.handleConsoles) // pairing: approve, place and revoke consoles
	s.mux.HandleFunc("GET /_/consoles/waiting", s.handleConsolesWaiting)
	s.mux.HandleFunc("POST /_/consoles/approve", s.handleConsolesApprove)
	s.mux.HandleFunc("POST /_/consoles/place", s.handleConsolesPlace)
	s.mux.HandleFunc("POST /_/consoles/revoke", s.handleConsolesRevoke)
	s.mux.HandleFunc("POST /_/consoles/user", s.handleConsolesUser)
	s.mux.HandleFunc("POST /_/consoles/clear", s.handleConsolesClear)

	s.mux.HandleFunc("GET /{site}/{$}", s.handleSiteRoot)
	s.mux.HandleFunc("GET /{site}/{slug}", s.handleDash)
	s.mux.HandleFunc("GET /{site}/_/static/", siteStatic(static))
	s.mux.HandleFunc("GET /{site}/_/sse", s.handleSSE)
	s.mux.HandleFunc("GET /{site}/_/reload", s.handleReload)
	s.mux.HandleFunc("GET /{site}/_/goto", s.handleGoto)
	s.mux.HandleFunc("GET /{site}/_/alert", s.handleAlert)
	s.mux.HandleFunc("POST /{site}/_/alert/dismiss", s.handleAlertDismiss)
	s.mux.HandleFunc("GET /{site}/_/sound/{path...}", s.handleSound)
	s.mux.HandleFunc("GET /{site}/_/image/{name}", s.handleImage)
	s.mux.HandleFunc("GET /{site}/_/picture/{entity}", s.handleEntityPicture)
	s.mux.HandleFunc("GET /{site}/_/globe/{file}", s.handleGlobe)
	s.mux.HandleFunc("POST /{site}/_/sound-status", s.handleSoundStatus)
	s.mux.HandleFunc("GET /{site}/_/cells/{id}", s.handleCell)
	s.mux.HandleFunc("POST /{site}/_/action/{id}", s.handleAction)
	s.mux.HandleFunc("POST /{site}/_/slider/{id}", s.handleSlider)
	s.mux.HandleFunc("GET /_/login", s.handleLogin) // standalone: the admin's sign-in
	s.mux.HandleFunc("POST /_/login", s.handleLogin)
	s.mux.HandleFunc("POST /_/logout", s.handleLogout)

	// The JSON debug API is not used by the UI (htmx exchanges HTML); expose it
	// only when DEBUG_API is set, so an exposed instance has no read-everything /
	// call-anything surface, and with pairing only to the signed-in admin: a
	// paired console presses its site's controls, nothing else.
	if s.cfg.DebugAPI {
		s.mux.HandleFunc("GET /_/api/states", adminOnly(s.handleStates))
		s.mux.HandleFunc("GET /_/api/state/{id}", adminOnly(s.handleState))
		s.mux.HandleFunc("POST /_/api/call", adminOnly(s.handleCall))
	}
}

// adminOnly serves h to the admin: anyone without pairing, Home Assistant's
// sidebar, or the signed-in admin; a paired console gets 403.
func adminOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isAdmin(r) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "the debug API is the signed-in admin's"})
			return
		}
		h(w, r)
	}
}

// handleCall invokes a Home Assistant service. Terminal-verifiable:
//
//	curl -X POST localhost:8080/_/api/call \
//	  -d '{"domain":"switch","service":"turn_on","target":{"entity_id":"switch.demo_outlet"}}'
func (s *Server) handleCall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Domain      string         `json:"domain"`
		Service     string         `json:"service"`
		ServiceData map[string]any `json:"service_data"`
		Target      map[string]any `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid JSON body"})
		return
	}
	if req.Domain == "" || req.Service == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "domain and service are required"})
		return
	}
	if err := s.src.CallService(req.Domain, req.Service, req.ServiceData, req.Target); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"domain":  req.Domain,
		"service": req.Service,
		"target":  req.Target,
	})
}

// handleStates returns every known entity state. Terminal-verifiable:
//
//	curl -s localhost:8080/_/api/states
func (s *Server) handleStates(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.src.All())
}

// handleState returns one entity. In mock mode unknown ids are fabricated on
// read (always 200); the live client returns 404 for unknown ids.
//
//	curl -s localhost:8080/_/api/state/sensor.cpu
func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	st, ok := s.src.State(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "unknown entity", "entity_id": id})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleHealth reports liveness, the current mode, and each site file's
// state (pages served, and the problems if the last change failed to load).
// Terminal-verifiable:
//
//	curl -s localhost:8080/healthz
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"mock":   s.cfg.Mock,
		"addon":  s.cfg.Addon,
		"sites":  s.siteList(),
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

// handleReload answers a page's reload hook (fired by the SSE "reload" event
// after the site file changes) by telling htmx to refresh the whole page.
func (s *Server) handleReload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("HX-Refresh", "true")
	w.WriteHeader(http.StatusOK)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// logRequests emits one structured line per request: method, path, status,
// dur. What pages ask for on their own (routine) is logged at DEBUG, so a
// console's polls, drawings and files don't fill the log (in the app,
// Home Assistant's, often on an SD card); page loads, actions and failures
// at INFO, and server errors at WARN.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		level := slog.LevelInfo
		switch {
		case rec.status >= 500:
			level = slog.LevelWarn
		case routine(r, rec.status):
			level = slog.LevelDebug
		}
		if !s.log.Enabled(r.Context(), level) {
			return // most requests are routine, and their line is dropped
		}
		s.log.Log(r.Context(), level, "request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"dur", time.Since(start).String(),
			"ua", r.UserAgent(),
		)
	})
}

// routineParts are the server's paths (serverPath) that pages ask for on
// their own, again and again: files, element polls and chart and slider
// drawings, the live stream and what its events fetch, alert sounds, the
// Consoles page's codes, and the health check.
var routineParts = []string{"/_/static/", "/_/cells/", "/_/sse", "/_/reload", "/_/goto", "/_/alert",
	"/_/sound/", "/_/consoles/waiting", "/healthz"}

// routine reports whether a request is one a page makes on its own, and was
// answered without a failure.
func routine(r *http.Request, status int) bool {
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || status >= 400 {
		return false
	}
	p := serverPath(r.URL.Path)
	for _, part := range routineParts {
		if strings.HasPrefix(p, part) {
			return true
		}
	}
	return false
}

// statusRecorder captures the response status for logging.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap exposes the underlying ResponseWriter so http.ResponseController can
// reach its Flusher and deadline setters — required for the SSE stream to
// flush and to clear the server's WriteTimeout on the long-lived connection.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }
