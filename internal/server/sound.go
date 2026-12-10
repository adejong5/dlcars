package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/ha"
	"github.com/adejong5/dlcars/internal/slider"
)

// LCARdS's alert sounds (ADR 0021). When a page takes a new alert mode it
// plays the sound LCARdS's SoundManager would play on that screen:
// LCARdS's settings (its helpers, and its storage's global, user and
// device scopes, the console being the device and standing for its user)
// decide whether, how loud and which file, and the file is one Home
// Assistant serves, passed on by the server, so a console need not reach
// Home Assistant. The page reports when its browser won't play it.

// alertSounds caches LCARdS's sound files and storage, and keeps what each
// console last reported about playing one.
type alertSounds struct {
	mu      sync.Mutex
	files   map[string]soundFile   // path → file
	size    int                    // the files' bytes
	storage map[string]storedValue // LCARdS storage key → value
	status  map[string]soundStatus // console hash → what it reported
}

type soundFile struct {
	data  []byte
	ctype string
}

type storedValue struct {
	raw json.RawMessage
	at  time.Time
}

type soundStatus struct {
	status string // played, blocked, unsupported
	at     time.Time
}

const (
	soundCacheMax = 32 << 20         // the sound files kept in memory
	storageTTL    = 30 * time.Second // how long LCARdS's settings are kept
)

// soundEvents are LCARdS's sound events for the modes a page takes.
var soundEvents = map[string]string{
	"red_alert": "alert_red", "yellow_alert": "alert_yellow", "blue_alert": "alert_blue",
	"gray_alert": "alert_gray", "black_alert": "alert_black", alertGreen: "alert_clear",
}

// stored is a key of LCARdS's storage, decoded into v; false when it has
// none or can't be read.
func (s *Server) stored(l ha.LCARdS, key string, v any) bool {
	s.sound.mu.Lock()
	e, ok := s.sound.storage[key]
	s.sound.mu.Unlock()
	if !ok || time.Since(e.at) > storageTTL {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		raw, err := l.Storage(ctx, key)
		cancel()
		if err != nil {
			raw = nil
		}
		e = storedValue{raw: raw, at: time.Now()}
		s.sound.mu.Lock()
		if s.sound.storage == nil {
			s.sound.storage = map[string]storedValue{}
		}
		s.sound.storage[key] = e
		s.sound.mu.Unlock()
	}
	if len(e.raw) == 0 || string(e.raw) == "null" {
		return false
	}
	return json.Unmarshal(e.raw, v) == nil
}

// alertSound is the sound r's page plays as it goes from one mode to
// another, as a URL it fetches, and its volume, 0 to 1; "" for none.
func (s *Server) alertSound(r *http.Request, from, to string) (string, float64) {
	event := soundEvents[to]
	l, ok := s.src.(ha.LCARdS)
	if from == to || event == "" || !ok {
		return "", 0
	}
	// The scopes, device then user: the console's own LCARdS record, and
	// the record of the user it stands for.
	var scopes [2]map[string]any // device, user
	if d, ok := s.console(r); ok {
		if d.LCARdSID != "" {
			s.stored(l, "_device_"+d.LCARdSID, &scopes[0])
		}
		if d.User != "" {
			s.stored(l, "_user_"+d.User, &scopes[1])
		}
	}
	scoped := func(key string) (any, bool) {
		for _, sc := range scopes {
			if v, ok := sc[key]; ok && v != nil {
				return v, true
			}
		}
		return nil, false
	}
	helper := func(id string) string {
		st, _ := s.src.State(id)
		return st.State
	}

	on := helper("input_boolean.lcards_sound_enabled") == "on"
	if v, ok := scoped("sound_enabled"); ok {
		on = v == true || v == "on"
	}
	if !on || helper("input_boolean.lcards_sound_alerts") == "off" {
		return "", 0
	}
	volume := 0.5
	if f, err := strconv.ParseFloat(helper("input_number.lcards_sound_volume"), 64); err == nil {
		volume = f
	}
	if v, ok := scoped("sound_volume"); ok {
		switch x := v.(type) {
		case float64:
			volume = x
		case string:
			if f, err := strconv.ParseFloat(x, 64); err == nil {
				volume = f
			}
		}
	}
	volume = min(1, max(0, volume))

	req := slider.SoundRequest{Event: event}
	if v, ok := scoped("sound_scheme"); ok {
		if name, ok := v.(string); ok {
			req.Schemes = append(req.Schemes, name)
		}
	}
	req.Schemes = append(req.Schemes, helper("input_select.lcards_sound_scheme"))
	s.stored(l, "custom_sound_schemes", &req.Custom)
	s.stored(l, "sound_overrides", &req.Overrides[0])
	for i, sc := range []map[string]any{scopes[1], scopes[0]} { // user, device
		if o, ok := sc["sound_overrides"].(map[string]any); ok {
			req.Overrides[i+1] = o
		}
	}
	url, unsupported, err := s.sliders.AlertSound(req)
	switch {
	case err != nil:
		s.log.Error("alert sound", "err", err)
		return "", 0
	case unsupported != "":
		s.log.Info("alert sound from Home Assistant's media library: only a browser running LCARdS plays it", "sound", unsupported)
		return "", 0
	case url == "":
		return "", 0
	case strings.HasPrefix(url, "http://"), strings.HasPrefix(url, "https://"):
		return url, volume
	case ha.SoundPath(url):
		return "_/sound" + url, volume
	}
	return "", 0
}

// soundTrigger is the HX-Trigger header of an answer that moves a page to
// a new mode: its charts and sliders redraw, and with src set, it plays
// the sound (frame.html).
func soundTrigger(src string, volume float64) string {
	if src == "" {
		return "dlcars-alert"
	}
	b, _ := json.Marshal(map[string]any{"dlcars-alert": "", "dlcars-sound": map[string]any{"src": src, "volume": volume}})
	return string(b)
}

// handleSound passes on a sound file Home Assistant serves:
// /<site>/_/sound/lcards/sounds/... is Home Assistant's /lcards/sounds/....
func (s *Server) handleSound(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.requestSite(w, r); !ok {
		return
	}
	path := "/" + r.PathValue("path")
	l, ok := s.src.(ha.LCARdS)
	if !ok || !ha.SoundPath(path) {
		http.NotFound(w, r)
		return
	}
	s.sound.mu.Lock()
	f, ok := s.sound.files[path]
	s.sound.mu.Unlock()
	if !ok {
		data, ctype, err := l.Sound(r.Context(), path)
		if err != nil {
			s.log.Warn("alert sound", "path", path, "err", err)
			http.Error(w, "no such sound", http.StatusNotFound)
			return
		}
		if ctype == "" || !strings.HasPrefix(ctype, "audio/") {
			ctype = "audio/mpeg"
		}
		f = soundFile{data, ctype}
		s.sound.mu.Lock()
		if s.sound.files == nil || s.sound.size+len(data) > soundCacheMax {
			s.sound.files, s.sound.size = map[string]soundFile{}, 0
		}
		s.sound.files[path] = f
		s.sound.size += len(data)
		s.sound.mu.Unlock()
	}
	w.Header().Set("Content-Type", f.ctype)
	w.Header().Set("Cache-Control", "max-age=3600")
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(string(f.data)))
}

// handleSoundStatus takes what a console's page says of playing an alert
// sound: played, blocked (the browser wants a tap on the page first) or
// unsupported (it can't play the file). The Consoles tab shows it.
func (s *Server) handleSoundStatus(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("HX-Request") != "true" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if _, _, ok := s.requestSite(w, r); !ok {
		return
	}
	status := r.FormValue("status")
	d, paired := s.console(r)
	if paired && (status == "played" || status == "blocked" || status == "unsupported") {
		s.sound.mu.Lock()
		if s.sound.status == nil {
			s.sound.status = map[string]soundStatus{}
		}
		s.sound.status[d.Hash] = soundStatus{status, time.Now()}
		s.sound.mu.Unlock()
	}
	w.WriteHeader(http.StatusNoContent)
}

// soundState is what a console last said of playing an alert sound, if
// anything.
func (s *Server) soundState(hash string) (string, time.Time) {
	s.sound.mu.Lock()
	defer s.sound.mu.Unlock()
	st := s.sound.status[hash]
	return st.status, st.at
}
