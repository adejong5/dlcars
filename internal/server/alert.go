package server

import (
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strings"
	"sync"

	"github.com/adejong5/dlcars/internal/render"
	"github.com/adejong5/dlcars/internal/site"
	"github.com/adejong5/dlcars/internal/tpl"
)

// LCARdS's alert mode (ADR 0021): Home Assistant's
// input_select.lcards_alert_mode holds it, and a site that follows it
// recolors its pages as LCARdS recolors its dashboards, with LCARdS's own
// transform (slider.Engine.AlertVars) over the theme's CSS variables.
//
// What a page shows is the mode its browser has taken, kept in a session
// cookie: a change of mode is taken at once, and so is the mode on a page
// opened while LCARdS's auto switch is on. A page opened during an alert
// with it off keeps the theme's colors until the mode next changes, as
// LCARdS's do; the server's own reloads and moves keep what a page shows.
const (
	alertEntity     = "input_select.lcards_alert_mode"
	alertAutoSwitch = "input_boolean.lcards_alert_mode_auto_switch"
	alertLabPrefix  = "input_number.lcards_alert_lab_"
	alertCookie     = "dlcars_alert"
	alertGreen      = "green_alert" // normal: the theme's own colors
)

// alertModes are the modes LCARdS's helper takes.
var alertModes = map[string]bool{
	"green_alert": true, "red_alert": true, "yellow_alert": true,
	"blue_alert": true, "gray_alert": true, "black_alert": true,
}

// The events a site's stream sends for the alert (frame.html's hooks): the
// mode changed, or the Alert Mode Lab's colors for it did.
const (
	evAlert    = "alert"
	evAlertLab = "alert-lab"
)

// alertTextFills are the fills, besides the controls' own, that a control's
// text sits on and that an alert recolors: the sidebar's blocks, the elbow
// under blocks 03 and 09, the home block, and the palette's colors, which
// a site file may give a control or a sidebar button. Each gets a text
// color that reads on it in an alert (render.ReadableText); a button's
// text reads it as var(--orange-text …).
var alertTextFills = func() []string {
	fs := []string{"--home-fill", "--elbow-lower", "--block-4-fill", "--block-5-fill", "--block-6-fill",
		"--block-7-fill", "--block-8-fill", "--block-10-fill"}
	for _, p := range site.Palette {
		fs = append(fs, "--"+p)
	}
	return fs
}()

// alertColors caches each theme's recolored variables in each mode, for
// the Alert Mode Lab settings they were worked out with.
type alertColors struct {
	mu   sync.Mutex
	vars map[string]alertVars // theme|mode → its colors
}

type alertVars struct {
	lab     string            // the Lab's settings, as a key
	changed map[string]string // the variables the mode changes
}

// currentAlert is the mode for r's browser: one aimed at its console
// (targets.go), or the mode LCARdS's helper holds; normal when Home
// Assistant has no helper, or it holds something else.
func (s *Server) currentAlert(r *http.Request) string {
	if d, ok := pairedDevice(r); ok {
		if m := s.consoleMode(d.Hash); m != "" {
			return m
		}
	}
	return s.helperAlert()
}

// alertAutoSwitchOn reports whether LCARdS's auto switch is on: a page
// opened during an alert shows it from the start.
func (s *Server) alertAutoSwitchOn() bool {
	st, ok := s.src.State(alertAutoSwitch)
	return ok && st.State == "on"
}

// alertLab is the Alert Mode Lab's helpers Home Assistant has, by their
// names less "input_number.lcards_", as LCARdS reads them.
func (s *Server) alertLab() map[string]string {
	lab := map[string]string{}
	for _, st := range s.src.All() {
		if strings.HasPrefix(st.EntityID, alertLabPrefix) {
			lab[strings.TrimPrefix(st.EntityID, "input_number.lcards_")] = st.State
		}
	}
	return lab
}

// alertChanged is the variables of theme that mode recolors, with their
// alert colors; nil for normal, or when they can't be worked out.
func (s *Server) alertChanged(theme, mode string) map[string]string {
	if mode == alertGreen || !alertModes[mode] {
		return nil
	}
	lab := s.alertLab()
	keys := make([]string, 0, len(lab))
	for k, v := range lab {
		keys = append(keys, k+"="+v)
	}
	sort.Strings(keys)
	key := strings.Join(keys, ";")

	s.alert.mu.Lock()
	defer s.alert.mu.Unlock()
	if s.alert.vars == nil {
		s.alert.vars = map[string]alertVars{}
	}
	if av, ok := s.alert.vars[theme+"|"+mode]; ok && av.lab == key {
		return av.changed
	}
	vars := render.ThemeVars(theme)
	changed, err := s.sliders.AlertVars(vars, mode, lab)
	if err != nil {
		s.log.Error("alert colors", "theme", theme, "mode", mode, "err", err)
		return nil
	}
	render.ReadableText(vars, changed, alertTextFills)
	s.alert.vars[theme+"|"+mode] = alertVars{lab: key, changed: changed}
	return changed
}

// alertCSS is the stylesheet that recolors a page under theme for mode:
// the theme's variables it changes, on the root element; empty for normal.
func (s *Server) alertCSS(theme, mode string) template.CSS {
	changed := s.alertChanged(theme, mode)
	if len(changed) == 0 {
		return ""
	}
	names := make([]string, 0, len(changed))
	for n := range changed {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	b.WriteString(":root {")
	for _, n := range names {
		fmt.Fprintf(&b, " %s: %s;", n, changed[n])
	}
	b.WriteString(" }")
	return template.CSS(b.String())
}

// alertVarsFor is theme's variables in mode's colors, for drawings
// (charts and sliders) made outside the page's stylesheets.
func (s *Server) alertVarsFor(theme, mode string) map[string]string {
	vars := render.ThemeVars(theme)
	changed := s.alertChanged(theme, mode)
	if len(changed) == 0 {
		return vars
	}
	out := make(map[string]string, len(vars))
	for k, v := range vars {
		out[k] = v
	}
	for k, v := range changed {
		out[k] = v
	}
	return out
}

// shownAlert is the mode a site's page in this browser shows: the current
// one if the browser has taken it, else normal; always normal for a site
// that ignores alerts or doesn't exist.
func (s *Server) shownAlert(r *http.Request, siteName string) string {
	ix, ok := s.siteIndex(siteName)
	if !ok || !ix.site.Follows() {
		return alertGreen
	}
	cur := s.currentAlert(r)
	if c, err := r.Cookie(alertCookie); err == nil && c.Value == cur {
		return cur
	}
	return alertGreen
}

// openAlert is the mode a site's page being opened shows: what the browser
// shows, or with LCARdS's auto switch on, the current mode. The browser
// takes it.
func (s *Server) openAlert(w http.ResponseWriter, r *http.Request, siteName string) string {
	ix, ok := s.siteIndex(siteName)
	if !ok || !ix.site.Follows() {
		return alertGreen
	}
	mode := s.shownAlert(r, siteName)
	if mode == alertGreen && s.alertAutoSwitchOn() {
		mode = s.currentAlert(r)
	}
	takeAlert(w, r, mode)
	return mode
}

// takeAlert records in the browser the mode its pages show, for the
// browser's session.
func takeAlert(w http.ResponseWriter, r *http.Request, mode string) {
	http.SetCookie(w, &http.Cookie{Name: alertCookie, Value: mode, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: secure(r)})
}

// handleAlert answers a site's page when its stream says the alert mode
// changed: the stylesheet for the new mode, which the browser takes, and
// the alert overlay (overlay.go). With lab set (the Alert Mode Lab's colors
// changed), the mode the page shows stays as it is. Either way the page's
// charts and sliders are told to draw themselves again. With msg set (the
// alert message changed), the answer is only the overlay.
func (s *Server) handleAlert(w http.ResponseWriter, r *http.Request) {
	name, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	mode := alertGreen
	sound, volume := "", 0.0
	if ix.site.Follows() {
		if q.Has("lab") || q.Has("msg") {
			mode = s.shownAlert(r, name)
		} else {
			mode = s.currentAlert(r)
			from := alertGreen
			if c, err := r.Cookie(alertCookie); err == nil {
				from = c.Value
			}
			sound, volume = s.alertSound(r, from, mode)
			takeAlert(w, r, mode)
			clearDismissed(w, r, mode)
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	ov := s.overlayFor(r, ix, mode)
	if q.Has("msg") {
		if err := s.render.Fragment(w, "alert-overlay", ov); err != nil {
			s.log.Error("render alert overlay", "err", err)
		}
		return
	}
	w.Header().Set("HX-Trigger", soundTrigger(sound, volume))
	if err := s.render.Fragment(w, "alert-colors", s.alertCSS(s.pageTheme(r.Context(), name, q.Get("page")), mode)); err != nil {
		s.log.Error("render alert colors", "err", err)
	}
	ov.OOB = true
	if err := s.render.Fragment(w, "alert-overlay", ov); err != nil {
		s.log.Error("render alert overlay", "err", err)
	}
}

// showsOverlayText reports whether r's console shows the overlay text
// whose template's result is id: its mode is a condition the overlay
// shows, not dismissed there, and the text is its condition's. A text the
// console doesn't show comes with the overlay when its mode changes.
func (s *Server) showsOverlayText(r *http.Request, ix *index, id string) bool {
	mode := s.currentAlert(r)
	ov := ix.site.Overlay
	if _, ok := conditionText[mode]; !ok || (ov != nil && ov.Off) {
		return false
	}
	if c, err := r.Cookie(alertDismissed); err == nil && c.Value == mode {
		return false
	}
	l := ov.For(mode)
	for _, t := range []site.Template{l.AlertTextTpl, l.SubTextTpl} {
		if !t.IsZero() && tpl.ID(t) == id {
			return true
		}
	}
	return false
}

// isAlertEntity reports whether id is one of the helpers LCARdS's alert
// mode follows: the mode or an Alert Mode Lab setting. The alert message
// helper is shown by a template (overlayTemplates).
func isAlertEntity(id string) bool {
	return id == alertEntity || strings.HasPrefix(id, alertLabPrefix)
}

// alertEvent is the event a site's stream, for r's console, sends for a
// changed entity: one of the alert's, or the result of a template of the
// overlay's texts it shows, for a site that follows it; "" otherwise.
func (s *Server) alertEvent(r *http.Request, siteName, id string) string {
	if !isAlertEntity(id) && !tpl.IsID(id) {
		return ""
	}
	ix, ok := s.siteIndex(siteName)
	if !ok || !ix.site.Follows() {
		return ""
	}
	if tpl.IsID(id) {
		if ix.hasOverlayText(id) && s.showsOverlayText(r, ix, id) {
			return evAlertMessage // a text's template's result
		}
		return ""
	}
	switch id {
	case alertEntity:
		return evAlert
	}
	return evAlertLab
}
