package server

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/adejong5/dlcars/internal/devices"
	"github.com/adejong5/dlcars/internal/ha"
)

// LCARdS's alerts aimed at consoles (ADR 0021). LCARdS's actions aimed at
// some devices or users leave its helper alone and fire an lcards_event,
// which each browser running LCARdS takes for itself if it is one of
// them. The consoles are registered in LCARdS's device storage under
// their names, as such a browser registers itself, so actions can name
// them; a console that stands for a Home Assistant user is also reached
// by actions aimed at the user. Such an alert holds on its console until
// the helper next changes, as a browser's does until the helper's next
// update, and lasts until the server restarts.

// consoleAlerts are the alerts aimed at single consoles.
type consoleAlerts struct {
	mu    sync.Mutex
	alert map[string]consoleAlert // console hash → its alert

	registered map[string]time.Time // console hash → when it was last registered
	missing    bool                 // LCARdS's integration didn't answer the last registration

	users    []ha.User // Home Assistant's users, cached
	usersAt  time.Time
	usersErr error
}

// consoleAlert is a mode aimed at a console, and the helper as it was
// when it came (helperKey), which it holds over.
type consoleAlert struct {
	mode, over string
}

// registerEvery is how often a console's record is written again while it
// is open (its last_seen), as a browser's on each load.
const registerEvery = 10 * time.Minute

// lcards is the source's LCARdS integration, if it reaches one.
func (s *Server) lcards() (ha.LCARdS, bool) {
	l, ok := s.src.(ha.LCARdS)
	return l, ok && s.devices != nil
}

// helperAlert is the mode LCARdS's helper holds.
func (s *Server) helperAlert() string {
	st, ok := s.src.State(alertEntity)
	if !ok || !alertModes[st.State] {
		return alertGreen
	}
	return st.State
}

// helperKey is the helper's state and when it was last updated: a change
// of the helper, even back to a mode it held before, changes it.
func (s *Server) helperKey() string {
	st, _ := s.src.State(alertEntity)
	return st.State + "@" + st.LastUpdated.UTC().Format(time.RFC3339Nano)
}

// consoleMode is the mode aimed at a console, while the helper is as it
// was when the mode came; "" otherwise.
func (s *Server) consoleMode(hash string) string {
	if hash == "" {
		return ""
	}
	s.targets.mu.Lock()
	a, ok := s.targets.alert[hash]
	s.targets.mu.Unlock()
	if !ok || a.over != s.helperKey() {
		return ""
	}
	return a.mode
}

// consoleAlert is the mode a console shows, if its site follows LCARdS's
// alert mode, and whether it was aimed at the console alone.
func (s *Server) consoleAlert(d devices.Device) (mode string, aimed bool) {
	ix, ok := s.siteIndex(d.Site)
	if !ok || !ix.site.Follows() {
		return alertGreen, false
	}
	if m := s.consoleMode(d.Hash); m != "" {
		return m, true
	}
	return s.helperAlert(), false
}

// alertLabel is a mode as the Consoles tab names it: red_alert is "Red
// alert".
func alertLabel(mode string) string {
	return strings.ToUpper(mode[:1]) + strings.ReplaceAll(mode[1:], "_", " ")
}

// setConsoleMode aims mode at a console and tells its pages.
func (s *Server) setConsoleMode(hash, mode string) {
	s.targets.mu.Lock()
	if s.targets.alert == nil {
		s.targets.alert = map[string]consoleAlert{}
	}
	s.targets.alert[hash] = consoleAlert{mode: mode, over: s.helperKey()}
	s.targets.mu.Unlock()
	s.mu.Lock()
	for ch, st := range s.streams {
		if st.console == hash {
			send(ch, evAlert)
		}
	}
	s.mu.Unlock()
}

// lcardsEvent takes an lcards_event: an alert mode for the consoles it
// is aimed at.
func (s *Server) lcardsEvent(e ha.LCARdSEvent) {
	if e.Action != "set_alert_mode" || !alertModes[e.Mode] || s.devices == nil {
		return
	}
	devs, _ := s.devices.Devices()
	for _, d := range devs {
		if e.Targets(d.LCARdSID, d.User) {
			s.log.Info("alert aimed at console", "name", d.Name, "mode", e.Mode)
			s.setConsoleMode(d.Hash, e.Mode)
		}
	}
}

// SyncLCARdS registers every paired console with LCARdS's integration, in
// the background: call it whenever Home Assistant is (re)connected.
func (s *Server) SyncLCARdS() {
	if _, ok := s.lcards(); !ok {
		return
	}
	devs, seen := s.devices.Devices()
	go func() {
		for _, d := range devs {
			s.registerConsole(d, seen[d.Hash])
		}
	}()
}

// heartbeat registers a console again if it hasn't been lately: its pages
// call it as their stream opens.
func (s *Server) heartbeat(hash string) {
	if _, ok := s.lcards(); !ok || hash == "" {
		return
	}
	s.targets.mu.Lock()
	due := time.Since(s.targets.registered[hash]) >= registerEvery
	s.targets.mu.Unlock()
	if !due {
		return
	}
	devs, seen := s.devices.Devices()
	for _, d := range devs {
		if d.Hash == hash {
			go s.registerConsole(d, seen[hash])
		}
	}
}

// registerConsole writes a console's record in LCARdS's device storage, as
// a browser running LCARdS writes its own: its name (the console's, which
// it keeps as a kiosk's ?lcards_device= name is kept), when it was last
// seen, and its browser.
func (s *Server) registerConsole(d devices.Device, seen devices.Seen) {
	l, ok := s.lcards()
	if !ok || d.LCARdSID == "" {
		return
	}
	at := seen.At
	if at.IsZero() {
		at = time.Now()
	}
	data := map[string]any{"display_name": d.Name, "last_seen": at.UTC().Format(time.RFC3339)}
	if seen.Agent != "" {
		data["user_agent"] = seen.Agent
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err := l.RegisterDevice(ctx, d.LCARdSID, data)
	s.targets.mu.Lock()
	defer s.targets.mu.Unlock()
	if err != nil {
		if !s.targets.missing {
			s.log.Info("consoles not registered with LCARdS: is its integration installed?", "err", err)
		}
		s.targets.missing = true
		return
	}
	s.targets.missing = false
	if s.targets.registered == nil {
		s.targets.registered = map[string]time.Time{}
	}
	s.targets.registered[d.Hash] = time.Now()
}

// forgetConsole removes an unpaired console's record from LCARdS's storage.
func (s *Server) forgetConsole(d devices.Device) {
	l, ok := s.lcards()
	if !ok || d.LCARdSID == "" {
		return
	}
	s.targets.mu.Lock()
	delete(s.targets.registered, d.Hash)
	delete(s.targets.alert, d.Hash)
	s.targets.mu.Unlock()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := l.ForgetDevice(ctx, d.LCARdSID); err != nil {
			s.log.Debug("forget console in LCARdS", "name", d.Name, "err", err)
		}
	}()
}

// haUsers are Home Assistant's users a console can stand for, cached for a
// minute; an error when the token can't list them (it needs an admin's).
func (s *Server) haUsers() ([]ha.User, error) {
	l, ok := s.lcards()
	if !ok {
		return nil, nil
	}
	s.targets.mu.Lock()
	if time.Since(s.targets.usersAt) < time.Minute {
		us, err := s.targets.users, s.targets.usersErr
		s.targets.mu.Unlock()
		return us, err
	}
	s.targets.mu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	us, err := l.Users(ctx)
	s.targets.mu.Lock()
	s.targets.users, s.targets.usersErr, s.targets.usersAt = us, err, time.Now()
	s.targets.mu.Unlock()
	return us, err
}
