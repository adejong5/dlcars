package server

import (
	"fmt"
	"html/template"
	"net/http"

	"github.com/adejong5/dlcars/internal/site"
)

// The alert overlay (ADR 0021): while a page shows an alert, it shows
// LCARdS's alert symbol over the page, or in a band across it, as LCARdS's
// alert overlay card does, until it is dismissed on that screen or the
// mode changes. A dismiss is kept in a session cookie, so the server's own
// reloads keep it; reset dismiss modes also clear the alert everywhere.
const (
	alertMessage   = "input_text.lcards_alert_message"
	alertDismissed = "dlcars_alert_dismissed"
	evAlertMessage = "alert-message"
)

// conditionText is each condition's text under ALERT on LCARdS's alert
// symbol. Its colors, from LCARdS's alert component presets, are in
// components.compat.css.
var conditionText = map[string]string{
	"red_alert": "CONDITION: RED", "yellow_alert": "CONDITION: YELLOW", "blue_alert": "CONDITION: BLUE",
	"gray_alert": "CONDITION: GRAY", "black_alert": "CONDITION: BLACK",
}

// overlayView is the overlay a page shows: nothing unless Mode is set.
type overlayView struct {
	OOB                bool   // in an answer for the page's colors: swapped in by its id
	Mode               string // the condition shown; "" for none
	AlertText, SubText string
	Band               bool
	BandAt             template.CSS // where the band's middle line is: top or bottom
	BandH              int          // px
	Emblem             bool
	Auto               int  // seconds before a dismiss; 0: none
	Reset              bool // a dismiss also clears the alert
}

// alertBar is one of the symbol's twelve bars: its top and bottom, in the
// symbol's coordinates, and its sweep's delay in ms.
type alertBar struct {
	Y1, Y2 string
	Delay  int
}

// alertBars are LCARdS's alert symbol's bars, six in each cap. The sweep
// runs as LCARdS's stagger-flash does, a twelfth of its 2 s apart: the top
// cap down and the bottom cap up, toward the middle.
var alertBars = func() []alertBar {
	ys := []float64{0, 3.473, 6.946, 10.420, 13.884, 17.357, 54.234, 57.713, 61.187, 64.660, 68.133, 71.608}
	bars := make([]alertBar, len(ys))
	for i, y := range ys {
		step := i
		if i >= 6 {
			step = 11 - i
		}
		bars[i] = alertBar{fmt.Sprintf("%.3f", y), fmt.Sprintf("%.3f", y+1.882), step * 2000 / 12}
	}
	return bars
}()

// Bars are the symbol's bars.
func (o overlayView) Bars() []alertBar { return alertBars }

// The band's sizes, from its height: the symbol LCARdS's default four
// times the band's height, its width keeping the symbol's shape.
func (o overlayView) HalfH() int   { return o.BandH / 2 }
func (o overlayView) EmblemH() int { return 4 * o.BandH }
func (o overlayView) EmblemW() int { return o.EmblemH() * 136 / 100 }
func (o overlayView) HalfEH() int  { return o.EmblemH() / 2 }
func (o overlayView) HalfEW() int  { return o.EmblemW() / 2 }

// Vals is the dismiss request's form, which names the condition dismissed.
func (o overlayView) Vals() template.HTMLAttr {
	return template.HTMLAttr(fmt.Sprintf(`hx-vals='{"mode":"%s"}'`, o.Mode))
}

// overlayFor is the overlay a site's page showing mode draws for r.
func (s *Server) overlayFor(r *http.Request, ix *index, mode string) overlayView {
	text, ok := conditionText[mode]
	ov := ix.site.Overlay
	if !ok || !ix.site.Follows() || (ov != nil && ov.Off) {
		return overlayView{}
	}
	if c, err := r.Cookie(alertDismissed); err == nil && c.Value == mode {
		return overlayView{}
	}
	l := ov.For(mode)
	v := overlayView{Mode: mode, AlertText: "ALERT", SubText: text,
		Band: l.Display == "band", BandH: 32, Emblem: !l.NoEmblem,
		Reset: l.DismissMode == "reset" || l.DismissMode == "auto-reset"}
	if l.DismissMode == "auto-dismiss" || l.DismissMode == "auto-reset" {
		v.Auto = l.AutoSeconds
	}
	if l.AlertText != "" {
		v.AlertText = l.AlertText
	}
	switch l.SubText {
	case "":
	case site.MessageHelper:
		if st, ok := s.src.State(alertMessage); ok && st.State != "" && st.State != "unknown" && st.State != "unavailable" {
			v.SubText = st.State // as written, as LCARdS's symbol shows it
		}
	default:
		v.SubText = l.SubText
	}
	if l.BandHeight > 0 {
		v.BandH = l.BandHeight
	}
	// The band's middle: at the edge, far enough in that the symbol (or
	// the dashes) stays 16px from it.
	half := v.HalfH()
	if v.Emblem {
		half = v.HalfEH()
	}
	at := "top: " + l.BandPosition
	switch l.BandPosition {
	case "top":
		at = fmt.Sprintf("top: %dpx", 16+half)
	case "bottom":
		at = fmt.Sprintf("bottom: %dpx", 16+half)
	case "", "center":
		at = "top: 50%"
	}
	v.BandAt = template.CSS(at)
	return v
}

// clearDismissed forgets a dismiss, for a mode other than the one dismissed.
func clearDismissed(w http.ResponseWriter, r *http.Request, mode string) {
	if c, err := r.Cookie(alertDismissed); err == nil && c.Value != mode {
		http.SetCookie(w, &http.Cookie{Name: alertDismissed, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
			SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil})
	}
}

// handleAlertDismiss dismisses the alert overlay on this screen, and for a
// reset dismiss mode, clears the alert: LCARdS's helper back to normal.
// The form names the condition dismissed; a dismiss of one the page no
// longer shows does nothing.
func (s *Server) handleAlertDismiss(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	name, ix, ok := s.requestSite(w, r)
	if !ok {
		return
	}
	mode := s.shownAlert(r, name)
	if v := s.overlayFor(r, ix, mode); v.Mode != "" && r.FormValue("mode") == mode {
		http.SetCookie(w, &http.Cookie{Name: alertDismissed, Value: mode, Path: "/", HttpOnly: true,
			SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil})
		d, paired := pairedDevice(r)
		switch {
		case !v.Reset:
		case paired && s.consoleMode(d.Hash) == mode:
			s.setConsoleMode(d.Hash, alertGreen) // aimed at this console: cleared on it
		case s.helperAlert() == mode:
			err := s.src.CallService("input_select", "select_option", map[string]any{"option": alertGreen},
				map[string]any{"entity_id": alertEntity})
			if err != nil {
				s.log.Error("clear alert", "err", err)
			}
		}
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := s.render.Fragment(w, "alert-overlay", overlayView{}); err != nil {
		s.log.Error("render alert overlay", "err", err)
	}
}
