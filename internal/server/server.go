// Package server wires the HTTP routes and middleware for Duotronic LCARS: the
// rendered pages, the SSE stream and fallback poll, control actions, /healthz,
// and the optional JSON debug API.
package server

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adejong5/dlcars/internal/chart"
	"github.com/adejong5/dlcars/internal/config"
	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/echarts"
	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/slider"
)

// chartEngines is how many charts are drawn at once, each on its own
// JavaScript engine (internal/echarts).
const chartEngines = 2

// Server holds shared dependencies for the HTTP handlers.
type Server struct {
	cfg     config.Config
	log     *slog.Logger
	src     ha.Source
	hist    *historyCache // nil when the source keeps no history
	render  *render.Renderer
	charts  *echarts.Engine
	sliders *slider.Engine

	chartVars map[string]string // the theme's CSS variables, for chart and slider colours
	chartMu   sync.Mutex
	drawn     map[string]drawnChart // chart id|width|height → its last drawing
	devices   *devices.Store        // nil: pairing off
	demoOnce  sync.Once
	demo      chartSource // the component demo chart's own mock
	mux       *http.ServeMux

	ix atomic.Pointer[index] // the current site; swapped whole on reload

	mu      sync.Mutex
	status  siteStatus             // reported by /healthz
	reloads map[chan struct{}]bool // open SSE streams → also told of status changes (the Core)

	addonInfo func(context.Context) (ha.AddonInfo, error) // nil outside the add-on
	cert      func() *x509.Certificate                    // the consoles' certificate; nil without HTTPS
}

// siteStatus is the site file's state as /healthz reports it.
type siteStatus struct {
	Path     string   `json:"path,omitempty"`
	Pages    int      `json:"pages"`
	Errors   []string `json:"errors,omitempty"`   // the last load's problems; the previous good site still serves
	Warnings []string `json:"warnings,omitempty"` // entity mismatches with Home Assistant (live mode)
}

// New builds a Server with its routes registered, serving no site (only the
// Core and component demo) until SetSite is called.
func New(cfg config.Config, log *slog.Logger, src ha.Source, rnd *render.Renderer) *Server {
	s := &Server{cfg: cfg, log: log, src: src, render: rnd, mux: http.NewServeMux(), reloads: map[chan struct{}]bool{},
		charts: echarts.New(chartEngines), sliders: slider.New(sliderEngines), chartVars: render.ThemeVars(cfg.Theme), drawn: map[string]drawnChart{}}
	if h, ok := src.(ha.Historian); ok {
		s.hist = newHistoryCache(h)
	}
	s.ix.Store(newIndex(emptySite))
	s.status.Path = cfg.SitePath
	s.routes()
	return s
}

func (s *Server) index() *index { return s.ix.Load() }

// SetSite makes st the served site (nil = none) and tells open pages to
// reload, since their elements may have changed.
func (s *Server) SetSite(st *site.Site) {
	if st == nil {
		st = emptySite
	}
	if h, ok := s.src.(ha.RangeHinter); ok {
		hintRanges(h, st)
	}
	s.ix.Store(newIndex(st))
	s.forgetCharts()
	s.mu.Lock()
	s.status.Pages, s.status.Errors = len(st.Pages), nil
	s.signal(false)
	s.mu.Unlock()
}

// signal tells open SSE streams to reload: every stream when the site
// changed, or only those watching the status (the Core). Call with mu held.
func (s *Server) signal(statusOnly bool) {
	for ch, watchesStatus := range s.reloads {
		if statusOnly && !watchesStatus {
			continue
		}
		select {
		case ch <- struct{}{}:
		default: // already pending
		}
	}
}

// SetAddonInfo gives the Core a way to ask the Supervisor about the add-on
// (its config folder and console port).
func (s *Server) SetAddonInfo(f func(context.Context) (ha.AddonInfo, error)) {
	s.addonInfo = f
}

// hintRanges tells a fabricating source the range each bar, meter and readout
// shows its entity on, so mock values fall inside it.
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
				for _, e := range sec.Elems {
					switch e.Kind {
					case site.ElemBar:
						h.HintRange(e.Entity, 0, e.Bar.Max)
					case site.ElemMeter:
						h.HintRange(e.Entity, e.Meter.Min, e.Meter.Max)
					case site.ElemReadout:
						h.HintRange(e.Entity, e.Readout.Min, e.Readout.Max)
					}
				}
			}
		}
	}
}

// SetSiteWarnings records the current site's entity warnings.
func (s *Server) SetSiteWarnings(w []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.Warnings = w
	s.signal(true)
}

// SetSiteError records why the site file failed to load; the current site
// keeps serving.
func (s *Server) SetSiteError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.Errors = strings.Split(err.Error(), "\n")
	s.signal(true)
}

// subscribeReload returns a channel signalled on each SetSite and, with
// status, also on each change to the site's errors or warnings.
func (s *Server) subscribeReload(status bool) (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	s.mu.Lock()
	s.reloads[ch] = status
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.reloads, ch)
		s.mu.Unlock()
	}
}

// Handler returns the root handler with middleware applied. ingress is
// outermost so the X-Ingress-Path prefix is available to every handler; the
// cross-origin check sits inside the logger so rejected requests are logged.
func (s *Server) Handler() http.Handler {
	return s.ingress(s.logRequests(http.NewCrossOriginProtection().Handler(s.mux)))
}

func (s *Server) routes() {
	// The site's pages are /<slug>. Everything else the server serves is
	// under /_/, which no slug can name, except the Core's LCARS tab at /
	// and the health check.
	s.mux.HandleFunc("GET /{$}", s.handleCore)    // the Core's LCARS tab: the site's state
	s.mux.HandleFunc("GET /{slug}", s.handleDash) // the site's pages
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.Handle("GET /_/static/", render.Static())
	s.mux.HandleFunc("GET /_/pages", s.handlePages)           // the site's pages and their addresses
	s.mux.HandleFunc("GET /_/components", s.handleComponents) // component demo
	s.mux.HandleFunc("GET /_/sse", s.handleSSE)
	s.mux.HandleFunc("GET /_/reload", s.handleReload)
	s.mux.HandleFunc("GET /_/cells/{id}", s.handleCell)
	s.mux.HandleFunc("POST /_/action/{id}", s.handleAction)
	s.mux.HandleFunc("POST /_/slider/{id}", s.handleSlider)
	s.mux.HandleFunc("GET /_/consoles", s.handleConsoles) // pairing: approve and revoke consoles
	s.mux.HandleFunc("GET /_/consoles/waiting", s.handleConsolesWaiting)
	s.mux.HandleFunc("POST /_/consoles/approve", s.handleConsolesApprove)
	s.mux.HandleFunc("POST /_/consoles/revoke", s.handleConsolesRevoke)
	s.mux.HandleFunc("GET /_/login", s.handleLogin) // standalone: the admin's sign-in
	s.mux.HandleFunc("POST /_/login", s.handleLogin)
	s.mux.HandleFunc("POST /_/logout", s.handleLogout)

	// The JSON debug API is not used by the UI (htmx exchanges HTML); expose it
	// only when DEBUG_API is set, so an exposed instance has no read-everything /
	// call-anything surface.
	if s.cfg.DebugAPI {
		s.mux.HandleFunc("GET /_/api/states", s.handleStates)
		s.mux.HandleFunc("GET /_/api/state/{id}", s.handleState)
		s.mux.HandleFunc("POST /_/api/call", s.handleCall)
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

// handleHealth reports liveness, the current mode, and the site file's state
// (pages served, and the problems if the last change failed to load). Terminal-verifiable:
//
//	curl -s localhost:8080/healthz
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	st := s.status
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"mock":   s.cfg.Mock,
		"addon":  s.cfg.Addon,
		"site":   st,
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

// logRequests emits one structured line per request: method, path, status, dur.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.log.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"dur", time.Since(start).String(),
			"ua", r.UserAgent(),
		)
	})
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
